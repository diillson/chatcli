/*
 * ChatCLI - Scheduler sinks: MongoDB and Amazon DocumentDB
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package sink

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/diillson/chatcli/cli/scheduler"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// MongoDB inserts each result as a document of a collection. It serves
// every server that speaks the MongoDB protocol: MongoDB itself, Atlas
// ("mongodb+srv://"), Amazon DocumentDB, Azure Cosmos DB for MongoDB.
//
//	mongodb://user:${CHATCLI_DELIVER_MONGO_PASSWORD}@host:27017/mydb#results
//	mongodb+srv://user:${CHATCLI_DELIVER_MONGO_PASSWORD}@cluster.example.net/mydb
//
// The database is the path of the address ("chatcli" when it has none)
// and the collection is what follows # ("bot_results" when nothing
// does). Everything else of the address is the driver's: TLS, the CA
// file, the replica set, the auth source.
//
// Retryable writes are off unless the address turns them on: DocumentDB
// does not support them, and one insert gains little from them.
type MongoDB struct{}

// Schemes implements scheduler.Sink.
func (MongoDB) Schemes() []string { return []string{"mongodb", "mongodb+srv"} }

const (
	mongoDefaultDB         = "chatcli"
	mongoDefaultCollection = "bot_results"
)

// mongoTimeout bounds one delivery, from the connection to the insert.
var mongoTimeout = 20 * time.Second

var mongoName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,119}$`)

// mongoParts splits a target into the address the driver takes, the
// database and the collection.
func mongoParts(target string) (uri, db, collection string, err error) {
	uri, collection, _ = strings.Cut(strings.TrimSpace(target), "#")
	if collection == "" {
		collection = mongoDefaultCollection
	}
	u, parseErr := url.Parse(uri)
	if parseErr != nil || u.Host == "" {
		return "", "", "", errors.New("not a mongodb address (use mongodb://user:password@host:27017/database#collection)")
	}
	db = strings.Trim(u.Path, "/")
	if db == "" {
		db = mongoDefaultDB
	}
	if !mongoName.MatchString(db) || !mongoName.MatchString(collection) || strings.HasPrefix(collection, "system.") {
		return "", "", "", fmt.Errorf("%q / %q is not a database and a collection", db, collection)
	}
	return uri, db, collection, nil
}

// Check implements scheduler.Sink.
func (MongoDB) Check(target string) (string, error) {
	target = strings.TrimSpace(target)
	uri, _, _, err := mongoParts(scheduler.FillDeliveryVars(target, "x"))
	if err != nil {
		return "", err
	}
	// A "+srv" address is resolved in DNS by the driver as soon as it is
	// read: checking a job must not reach the network, so its options
	// are checked when the result is sent.
	if strings.HasPrefix(strings.ToLower(uri), "mongodb+srv://") {
		return target, nil
	}
	if err := options.Client().ApplyURI(uri).Validate(); err != nil {
		return "", errors.New("the address is not one the MongoDB driver accepts")
	}
	return target, nil
}

// mongoDocument is the record as a document, with real dates.
func mongoDocument(rec scheduler.DeliveryRecord) bson.D {
	doc := bson.D{
		{Key: "job", Value: rec.Job}, {Key: "job_id", Value: string(rec.JobID)}, {Key: "run", Value: rec.Run},
		{Key: "outcome", Value: string(rec.Outcome)},
		{Key: "started_at", Value: rec.StartedAt}, {Key: "finished_at", Value: rec.FinishedAt},
		{Key: "delivered_at", Value: rec.DeliveredAt}, {Key: "duration_ms", Value: rec.DurationMS},
	}
	for _, f := range []struct{ key, value string }{{"model", rec.Model}, {"result", rec.Result}, {"error", rec.Error}} {
		if f.value != "" {
			doc = append(doc, bson.E{Key: f.key, Value: f.value})
		}
	}
	return doc
}

// Deliver implements scheduler.Sink.
func (MongoDB) Deliver(ctx context.Context, target string, _ []string, rec scheduler.DeliveryRecord) error {
	uri, db, collection, err := mongoParts(target)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, mongoTimeout)
	defer cancel()
	opts := options.Client().ApplyURI(uri).SetAppName("chatcli-scheduler").
		SetServerSelectionTimeout(mongoTimeout / 2).SetConnectTimeout(mongoTimeout / 2)
	if !strings.Contains(strings.ToLower(uri), "retrywrites=") {
		opts.SetRetryWrites(false)
	}
	client, err := mongo.Connect(opts)
	if err != nil {
		return errors.New("the address is not one the MongoDB driver accepts")
	}
	defer func() {
		closeCtx, done := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer done()
		_ = client.Disconnect(closeCtx)
	}()
	if _, err := client.Database(db).Collection(collection).InsertOne(ctx, mongoDocument(rec)); err != nil {
		return mongoError(err)
	}
	return nil
}

// mongoError keeps what the driver says without the address it was
// given, which may carry a password.
func mongoError(err error) error {
	var cmdErr mongo.CommandError
	if errors.As(err, &cmdErr) {
		return fmt.Errorf("%s: %s", cmdErr.Name, cmdErr.Message)
	}
	var writeErr mongo.WriteException
	if errors.As(err, &writeErr) && len(writeErr.WriteErrors) > 0 {
		return errors.New(writeErr.WriteErrors[0].Message)
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded), mongo.IsTimeout(err):
		return errors.New("no server answered in time: check the address, the network and TLS")
	case mongo.IsNetworkError(err):
		return errors.New("could not reach the server: check the address, the network and TLS")
	}
	return errors.New("the insert was refused: check the credentials and the permissions on the collection")
}

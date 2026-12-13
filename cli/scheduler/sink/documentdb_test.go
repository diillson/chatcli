/*
 * ChatCLI - Scheduler sinks: DynamoDB and MongoDB/DocumentDB
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package sink

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
)

// awsTestEnv gives the AWS chain static credentials and nothing of the
// machine the test runs on.
func awsTestEnv(t *testing.T) {
	t.Helper()
	none := filepath.Join(t.TempDir(), "none")
	t.Setenv("AWS_CONFIG_FILE", none)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", none)
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	t.Setenv("AWS_PROFILE", "")
	t.Setenv("AWS_ACCESS_KEY_ID", "AKIDEXAMPLE")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "secret-for-tests")
	t.Setenv("AWS_SESSION_TOKEN", "")
	t.Setenv("AWS_REGION", "")
	t.Setenv("AWS_DEFAULT_REGION", "")
}

func TestDynamoDBSinkPutsASignedItem(t *testing.T) {
	awsTestEnv(t)
	var body map[string]any
	var target, auth string
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		target, auth = r.Header.Get("X-Amz-Target"), r.Header.Get("Authorization")
		w.WriteHeader(status)
		if status != http.StatusOK {
			_, _ = w.Write([]byte(`{"__type":"com.amazonaws.dynamodb.v20120810#ResourceNotFoundException","message":"Requested resource not found"}`))
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	addr := "dynamodb://bot-results?region=sa-east-1&pk=job&sk=when&endpoint=" + srv.URL
	if err := (DynamoDB{}).Deliver(ctx, addr, nil, record()); err != nil {
		t.Fatal(err)
	}
	item, _ := body["Item"].(map[string]any)
	str := func(name string) string {
		v, _ := item[name].(map[string]any)
		s, _ := v["S"].(string)
		return s
	}
	if body["TableName"] != "bot-results" || str("job") != "pr-digest" || str("when") != "2026-12-13T09:00:02Z#r1" ||
		str("result") != "=2 open PRs" || str("outcome") != "success" || str("model") == "" {
		t.Errorf("the item: %v", body)
	}
	if n, _ := item["duration_ms"].(map[string]any); n["N"] != "2000" {
		t.Errorf("a number is a number: %v", item["duration_ms"])
	}
	if _, has := item["error"]; has {
		t.Error("an empty attribute is left out")
	}
	if target != "DynamoDB_20120810.PutItem" || !strings.Contains(auth, "Credential=AKIDEXAMPLE/") || !strings.Contains(auth, "/sa-east-1/dynamodb/aws4_request") {
		t.Errorf("a signed PutItem: %q %q", target, auth)
	}
	status = http.StatusBadRequest
	err := (DynamoDB{}).Deliver(ctx, addr, nil, record())
	if err == nil || !strings.Contains(err.Error(), "status 400: ResourceNotFoundException: Requested resource not found") {
		t.Errorf("the service's refusal in one line: %v", err)
	}
	if err := (DynamoDB{}).Deliver(ctx, "dynamodb://bot-results?endpoint="+srv.URL, nil, record()); err == nil || !strings.Contains(err.Error(), "region") {
		t.Errorf("with no region the error says so: %v", err)
	}
	if err := (DynamoDB{}).Deliver(ctx, "dynamodb://bot-results?region=sa-east-1&endpoint=http://127.0.0.1:1", nil, record()); err == nil {
		t.Error("a server that is not there is an error")
	}
	if dynamoEndpoint("us-east-1") != "https://dynamodb.us-east-1.amazonaws.com" || dynamoEndpoint("cn-north-1") != "https://dynamodb.cn-north-1.amazonaws.com.cn" {
		t.Error("the endpoint of a region")
	}
	if err := dynamoError(500, nil); err.Error() != "status 500" {
		t.Errorf("a refusal with no body: %v", err)
	}
	if err := dynamoError(400, []byte(`{"__type":"ValidationException","Message":"bad key"}`)); !strings.Contains(err.Error(), "ValidationException: bad key") {
		t.Errorf("the capitalised message: %v", err)
	}
	for _, bad := range []string{
		"dynamodb://", "dynamodb://ab", "dynamodb://my table", "dynamodb://t-ok?region=Sao Paulo",
		"dynamodb://t-ok?pk=a&sk=a", "dynamodb://t-ok?pk=1bad", "dynamodb://t-ok?endpoint=ftp://x", "dynamodb://t-ok?endpoint=nohost",
	} {
		if _, err := (DynamoDB{}).Check(bad); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
	if got, err := (DynamoDB{}).Check(" dynamodb://bot-results?region=us-east-1&profile=prod "); err != nil || got != "dynamodb://bot-results?region=us-east-1&profile=prod" {
		t.Errorf("a table with its region and profile: %q, %v", got, err)
	}
}

func TestMongoDBSinkReadsItsAddress(t *testing.T) {
	uri, db, coll, err := mongoParts("mongodb://app:pw@db.example.com:27017/reports?tls=true#digests")
	if err != nil || uri != "mongodb://app:pw@db.example.com:27017/reports?tls=true" || db != "reports" || coll != "digests" {
		t.Fatalf("address, database, collection: %q %q %q, %v", uri, db, coll, err)
	}
	if _, db, coll, _ = mongoParts("mongodb://localhost"); db != "chatcli" || coll != "bot_results" {
		t.Errorf("the defaults: %q %q", db, coll)
	}
	for _, good := range []string{
		"mongodb://app:${CHATCLI_DELIVER_MONGO}@docdb.cluster-x.us-east-1.docdb.amazonaws.com:27017/bots?tls=true&replicaSet=rs0&readPreference=secondaryPreferred&retryWrites=false#results",
		"mongodb+srv://app:${CHATCLI_DELIVER_MONGO}@cluster0.example.net/bots",
	} {
		if got, err := (MongoDB{}).Check(good); err != nil || got != good {
			t.Errorf("%s: %q, %v", good, got, err)
		}
	}
	for _, bad := range []string{
		"mongodb://", "mongodb://host/bad db", "mongodb://host/db#system.users", "mongodb://host/db#a b",
		"mongodb://host/db?maxPoolSize=many",
	} {
		if _, err := (MongoDB{}).Check(bad); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
	doc := mongoDocument(record())
	keys := make([]string, 0, len(doc))
	for _, e := range doc {
		keys = append(keys, e.Key)
		if e.Key == "finished_at" {
			if _, isTime := e.Value.(time.Time); !isTime {
				t.Error("a date is stored as a date")
			}
		}
	}
	if got := strings.Join(keys, " "); got != "job job_id run outcome started_at finished_at delivered_at duration_ms model result" {
		t.Errorf("the document, with no empty field: %s", got)
	}
}

// A server that is not there fails within the time a delivery has, and
// the error never repeats the address, which carries the password.
func TestMongoDBSinkFailsWithoutTheAddress(t *testing.T) {
	old := mongoTimeout
	mongoTimeout = 600 * time.Millisecond
	defer func() { mongoTimeout = old }()
	start := time.Now()
	err := (MongoDB{}).Deliver(context.Background(), "mongodb://app:hunter2@127.0.0.1:1/bots#results", nil, record())
	if err == nil || strings.Contains(err.Error(), "hunter2") || strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("an error with no address in it: %v", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Errorf("the delivery must give up in its own time, took %v", time.Since(start))
	}
	if err := (MongoDB{}).Deliver(context.Background(), "mongodb://", nil, record()); err == nil {
		t.Error("a bad address is refused when sending too")
	}
	for want, in := range map[string]error{
		"Unauthorized: not allowed on bots": mongo.CommandError{Name: "Unauthorized", Message: "not allowed on bots"},
		"duplicate key":                     mongo.WriteException{WriteErrors: mongo.WriteErrors{{Message: "duplicate key"}}},
		"in time":                           context.DeadlineExceeded,
		"refused":                           errors.New("mongodb://app:hunter2@host something odd"),
	} {
		if got := mongoError(in); !strings.Contains(got.Error(), want) || strings.Contains(got.Error(), "hunter2") {
			t.Errorf("mongoError(%v) = %v, want %q", in, got, want)
		}
	}
}

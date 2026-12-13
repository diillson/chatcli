/*
 * ChatCLI - Scheduler sinks: Amazon DynamoDB
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package sink

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/diillson/chatcli/cli/plugins"
	"github.com/diillson/chatcli/cli/scheduler"
)

// DynamoDB puts each result as an item of a table:
//
//	dynamodb://my-table
//	dynamodb://my-table?region=sa-east-1&profile=prod
//	dynamodb://my-table?pk=job&sk=when
//	dynamodb://my-table?endpoint=http://localhost:8000    (DynamoDB Local)
//
// The item's partition key (attribute "pk" unless ?pk= names another)
// is the job's name; its sort key ("sk", or ?sk=) is the time the run
// finished followed by the run, so the results of a job read in order.
// A table with a partition key alone keeps the latest result per job.
//
// The credentials are the ones of the AWS default chain (environment,
// shared config and profile, SSO, a role), as for any AWS tool: nothing
// is stored in the job. The service is spoken to over its HTTP API,
// signed with the signer the module already has.
type DynamoDB struct{}

// Schemes implements scheduler.Sink.
func (DynamoDB) Schemes() []string { return []string{"dynamodb"} }

type dynamoTarget struct {
	table, region, profile, endpoint string
	pk, sk                           string
}

var (
	dynamoTable = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,255}$`)
	dynamoAttr  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,254}$`)
	awsRegion   = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-\d$`)
)

func parseDynamo(target string) (dynamoTarget, error) {
	u, err := url.Parse(strings.TrimSpace(target))
	if err != nil {
		return dynamoTarget{}, errors.New("not a dynamodb address (use dynamodb://table?region=us-east-1)")
	}
	q := u.Query()
	t := dynamoTarget{
		table: u.Host + strings.Trim(u.Path, "/"), region: q.Get("region"), profile: q.Get("profile"),
		endpoint: q.Get("endpoint"), pk: q.Get("pk"), sk: q.Get("sk"),
	}
	if t.pk == "" {
		t.pk = "pk"
	}
	if t.sk == "" {
		t.sk = "sk"
	}
	switch {
	case !dynamoTable.MatchString(t.table):
		return dynamoTarget{}, fmt.Errorf("%q is not a table name", t.table)
	case !dynamoAttr.MatchString(t.pk) || !dynamoAttr.MatchString(t.sk) || t.pk == t.sk:
		return dynamoTarget{}, errors.New("pk and sk must be two different attribute names")
	case t.region != "" && !awsRegion.MatchString(t.region):
		return dynamoTarget{}, fmt.Errorf("%q is not a region", t.region)
	}
	if t.endpoint != "" {
		e, err := url.Parse(t.endpoint)
		if err != nil || (e.Scheme != "http" && e.Scheme != "https") || e.Host == "" {
			return dynamoTarget{}, fmt.Errorf("endpoint %q is not an http(s) URL", t.endpoint)
		}
	}
	return t, nil
}

// Check implements scheduler.Sink.
func (DynamoDB) Check(target string) (string, error) {
	target = strings.TrimSpace(target)
	if _, err := parseDynamo(scheduler.FillDeliveryVars(target, "x")); err != nil {
		return "", err
	}
	return target, nil
}

type dynamoValue map[string]string

// dynamoItem is the record as attributes; an empty text is left out.
func dynamoItem(t dynamoTarget, rec scheduler.DeliveryRecord) map[string]dynamoValue {
	item := map[string]dynamoValue{
		t.pk:          {"S": rec.Job},
		t.sk:          {"S": rec.FinishedAt.UTC().Format(time.RFC3339Nano) + "#" + rec.Run},
		"duration_ms": {"N": strconv.FormatInt(rec.DurationMS, 10)},
	}
	for name, value := range map[string]string{
		"job": rec.Job, "job_id": string(rec.JobID), "run": rec.Run, "outcome": string(rec.Outcome),
		"started_at": rec.StartedAt.UTC().Format(time.RFC3339), "finished_at": rec.FinishedAt.UTC().Format(time.RFC3339),
		"delivered_at": rec.DeliveredAt.UTC().Format(time.RFC3339), "model": rec.Model, "result": rec.Result, "error": rec.Error,
	} {
		if _, taken := item[name]; value != "" && !taken {
			item[name] = dynamoValue{"S": value}
		}
	}
	return item
}

// dynamoEndpoint is the service address of a region.
func dynamoEndpoint(region string) string {
	suffix := "amazonaws.com"
	if strings.HasPrefix(region, "cn-") {
		suffix = "amazonaws.com.cn"
	}
	return "https://dynamodb." + region + "." + suffix
}

// Deliver implements scheduler.Sink.
func (DynamoDB) Deliver(ctx context.Context, target string, _ []string, rec scheduler.DeliveryRecord) error {
	t, err := parseDynamo(target)
	if err != nil {
		return err
	}
	var opts []func(*awsconfig.LoadOptions) error
	if t.region != "" {
		opts = append(opts, awsconfig.WithRegion(t.region))
	}
	if t.profile != "" {
		opts = append(opts, awsconfig.WithSharedConfigProfile(t.profile))
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return fmt.Errorf("aws configuration: %w", err)
	}
	if cfg.Region == "" {
		return errors.New("no AWS region: add ?region=… to the target or set AWS_REGION")
	}
	creds, err := cfg.Credentials.Retrieve(ctx)
	if err != nil {
		return fmt.Errorf("aws credentials: %w", err)
	}
	body, err := json.Marshal(map[string]any{"TableName": t.table, "Item": dynamoItem(t, rec)})
	if err != nil {
		return err
	}
	endpoint := t.endpoint
	if endpoint == "" {
		endpoint = dynamoEndpoint(cfg.Region)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(endpoint, "/")+"/", bytes.NewReader(body)) // #nosec G107,G704 -- the service endpoint of the region, or the one the job's owner named; sent by the guarded client
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-amz-json-1.0")
	req.Header.Set("X-Amz-Target", "DynamoDB_20120810.PutItem")
	sum := sha256.Sum256(body)
	if err := v4.NewSigner().SignHTTP(ctx, creds, req, hex.EncodeToString(sum[:]), "dynamodb", cfg.Region, time.Now()); err != nil {
		return fmt.Errorf("sign: %w", err)
	}
	resp, err := plugins.NewGuardedHTTPClient(httpTimeout, false).Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			return fmt.Errorf("request failed: %w", urlErr.Err)
		}
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	reply, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	if resp.StatusCode/100 == 2 {
		return nil
	}
	return dynamoError(resp.StatusCode, reply)
}

// dynamoError turns the service's refusal into one line: the kind of
// error and what it says.
func dynamoError(status int, reply []byte) error {
	var e struct {
		Type    string `json:"__type"`
		Message string `json:"message"`
		Upper   string `json:"Message"`
	}
	_ = json.Unmarshal(reply, &e)
	kind := e.Type
	if i := strings.LastIndex(kind, "#"); i >= 0 {
		kind = kind[i+1:]
	}
	msg := e.Message
	if msg == "" {
		msg = e.Upper
	}
	if kind == "" && msg == "" {
		return fmt.Errorf("status %d", status)
	}
	return fmt.Errorf("status %d: %s", status, strings.TrimSpace(kind+": "+msg))
}

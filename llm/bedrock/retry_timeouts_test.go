/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package bedrock

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws/retry"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime/types"
)

// The SDK must hand a timeout back instead of sending the request again on
// its own, and must keep retrying what it retried before.
func TestRuntimeRetryerLeavesTimeoutsToTheCaller(t *testing.T) {
	var o bedrockruntime.Options
	leaveTimeoutsToCaller(&o)
	if o.Retryer == nil {
		t.Fatal("no retryer installed")
	}

	// What net/http returns when the client's time limit fires.
	httpTimeout := &url.Error{Op: "Post", URL: "https://bedrock-runtime.example", Err: context.DeadlineExceeded}
	if o.Retryer.IsErrorRetryable(fmt.Errorf("operation error Bedrock Runtime: Converse: %w", httpTimeout)) {
		t.Fatal("a timed-out request must not be retried inside the SDK")
	}
	if !o.Retryer.IsErrorRetryable(&types.ThrottlingException{}) {
		t.Fatal("throttling must keep the SDK's retries")
	}
	// Everything that is not a timeout is decided exactly as before.
	stock := retry.NewStandard()
	for _, err := range []error{
		&types.ThrottlingException{},
		&types.ServiceUnavailableException{},
		&types.ModelTimeoutException{},
		&types.ValidationException{},
		&types.AccessDeniedException{},
		io.ErrUnexpectedEOF,
	} {
		if got, want := o.Retryer.IsErrorRetryable(err), stock.IsErrorRetryable(err); got != want {
			t.Fatalf("%T: retryable = %v, the stock retryer says %v", err, got, want)
		}
	}
}

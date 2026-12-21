/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package bedrock

import (
	"context"
	"errors"
	"net"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/retry"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
)

// leaveTimeoutsToCaller is the bedrockruntime option that stops the SDK from
// retrying a request that timed out.
//
// The SDK retries a timeout like any other connection error, up to three
// attempts, and it does so inside every attempt of utils.Retry. With the
// ten-minute HTTP limit a model that never answered kept the turn waiting
// for half an hour before the first error surfaced, and for several times
// that once the outer retries ran. utils.Retry already decides what to do
// with a timeout (a quick one goes out again, one that used the whole
// limit does not), so the SDK hands every timeout straight back to it.
// Throttling and server errors keep the SDK's own retries.
func leaveTimeoutsToCaller(o *bedrockruntime.Options) {
	o.Retryer = retry.NewStandard(func(so *retry.StandardOptions) {
		so.Retryables = append([]retry.IsErrorRetryable{retry.IsErrorRetryableFunc(timeoutIsNotRetryable)}, so.Retryables...)
	})
}

// timeoutIsNotRetryable answers "no" for a timeout and has no opinion on
// anything else, so the SDK's own rules decide the rest.
func timeoutIsNotRetryable(err error) aws.Ternary {
	var ne net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
		return aws.FalseTernary
	}
	return aws.UnknownTernary
}

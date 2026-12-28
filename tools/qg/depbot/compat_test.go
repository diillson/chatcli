/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package depbot

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// operatorMod is operator/go.mod with the given k8s.io and
// controller-runtime versions.
func operatorMod(kube, runtime string) string {
	return fmt.Sprintf(`module github.com/diillson/chatcli/operator

go 1.27.1

require (
	github.com/diillson/chatcli v0.0.0
	k8s.io/api %[1]s
	k8s.io/apimachinery %[1]s
	k8s.io/client-go %[1]s
	sigs.k8s.io/controller-runtime %[2]s
)

require (
	k8s.io/klog/v2 v2.140.0 // indirect
)

replace github.com/diillson/chatcli => ../
`, kube, runtime)
}

// runtimeMod is the go.mod a controller-runtime release ships.
func runtimeMod(kube string) string {
	return fmt.Sprintf(`module sigs.k8s.io/controller-runtime

go 1.27.0

require (
	k8s.io/api %[1]s
	k8s.io/apimachinery %[1]s
	k8s.io/client-go %[1]s
)
`, kube)
}

func TestKubernetesCompat(t *testing.T) {
	t.Run("a k8s.io minor ahead of controller-runtime is named, library by library", func(t *testing.T) {
		reasons := KubernetesCompat(operatorMod("v0.38.0", "v0.25.3"), runtimeMod("v0.37.0"))
		assert.Equal(t, []string{
			"operator/go.mod: k8s.io/api v0.38.0 is ahead of sigs.k8s.io/controller-runtime v0.25.3, which is built for k8s.io/api v0.37",
			"operator/go.mod: k8s.io/apimachinery v0.38.0 is ahead of sigs.k8s.io/controller-runtime v0.25.3, which is built for k8s.io/apimachinery v0.37",
			"operator/go.mod: k8s.io/client-go v0.38.0 is ahead of sigs.k8s.io/controller-runtime v0.25.3, which is built for k8s.io/client-go v0.37",
		}, reasons)
	})
	t.Run("a patch within the same minor is fine", func(t *testing.T) {
		assert.Empty(t, KubernetesCompat(operatorMod("v0.37.4", "v0.25.3"), runtimeMod("v0.37.0")))
	})
	t.Run("the minor and its controller-runtime together are fine", func(t *testing.T) {
		assert.Empty(t, KubernetesCompat(operatorMod("v0.38.0", "v0.26.0"), runtimeMod("v0.38.0")))
	})
	t.Run("an older k8s.io than controller-runtime asks for is the build's business", func(t *testing.T) {
		assert.Empty(t, KubernetesCompat(operatorMod("v0.37.4", "v0.26.0"), runtimeMod("v0.38.0")))
	})
	t.Run("a module without controller-runtime has nothing to compare", func(t *testing.T) {
		assert.Empty(t, KubernetesCompat("module x\n\nrequire k8s.io/api v0.38.0\n", runtimeMod("v0.37.0")))
		assert.Equal(t, "", LeaderVersion("module x\n"))
		assert.Equal(t, "v0.25.3", LeaderVersion(operatorMod("v0.37.4", "v0.25.3")))
	})
}

func TestTouchesKubernetes(t *testing.T) {
	touches := func(diff string) bool { return EvaluateDiff(diff).TouchesKubernetes() }
	assert.True(t, touches(fileDiff("go.mod", "-\tk8s.io/api v0.37.4", "+\tk8s.io/api v0.38.0")), "the root module reaches the operator too")
	assert.True(t, touches(fileDiff("operator/go.mod", "-\tsigs.k8s.io/controller-runtime v0.25.3", "+\tsigs.k8s.io/controller-runtime v0.26.0")))
	assert.True(t, touches(fileDiff("operator/go.mod", "-\tk8s.io/klog/v2 v2.140.0 // indirect", "+\tk8s.io/klog/v2 v2.141.0 // indirect")))
	assert.False(t, touches(rootModBump))
	assert.False(t, touches(actionBump))
}

var kubeBump = fileDiff("go.mod",
	"-\tk8s.io/api v0.37.4",
	"+\tk8s.io/api v0.38.0") +
	fileDiff("operator/go.mod",
		"-\tk8s.io/api v0.37.4",
		"+\tk8s.io/api v0.38.0")

func TestRunWaitsForACompatibleControllerRuntime(t *testing.T) {
	// Behind the base, without the label and with failing checks: every
	// one of those would normally cost a CI run before the verdict.
	f := newFake(PR{Number: 1}, PR{Number: 2})
	f.diffs[1] = kubeBump
	f.behind[1] = 3
	f.checks[1] = append(green(), checkRun("Floor 1 · Build & Static", "Quality Gate", "COMPLETED", "FAILURE", "2026-12-28T09:00:00Z"))
	f.files = map[string]string{"#1 operator/go.mod": operatorMod("v0.38.0", "v0.25.3")}
	f.modules = map[string]string{"sigs.k8s.io/controller-runtime@v0.25.3": runtimeMod("v0.37.0")}

	outs, err := Run(f, Options{Required: required, Modules: f})
	require.NoError(t, err)
	// Neither labeled nor updated, and it does not hold the lane: #2 merges.
	assert.Equal(t, []string{"merge #2"}, f.calls)
	assert.Equal(t, ActionIncompatible, outs[0].Action)
	assert.Contains(t, f.reports[1], ReportMarker)
	assert.Contains(t, f.reports[1], "Waiting for a compatible release")
	assert.Contains(t, f.reports[1], "k8s.io/api v0.38.0 is ahead of sigs.k8s.io/controller-runtime v0.25.3")
}

func TestRunMergesKubernetesOnceControllerRuntimeCatchesUp(t *testing.T) {
	f := newFake(PR{Number: 1, Labels: []string{DepsLabel}})
	f.diffs[1] = fileDiff("go.mod",
		"-\tk8s.io/api v0.37.4",
		"+\tk8s.io/api v0.38.0") +
		fileDiff("operator/go.mod",
			"-\tk8s.io/api v0.37.4",
			"-\tsigs.k8s.io/controller-runtime v0.25.3",
			"+\tk8s.io/api v0.38.0",
			"+\tsigs.k8s.io/controller-runtime v0.26.0")
	f.files = map[string]string{"#1 operator/go.mod": operatorMod("v0.38.0", "v0.26.0")}
	f.modules = map[string]string{"sigs.k8s.io/controller-runtime@v0.26.0": runtimeMod("v0.38.0")}

	outs, err := Run(f, Options{Required: required, Modules: f})
	require.NoError(t, err)
	assert.Equal(t, []string{"merge #1"}, f.calls)
	assert.Equal(t, ActionMerge, outs[0].Action)
	assert.Equal(t, "", f.reports[1], "nothing left to explain")
}

func TestRunDoesNotGuessWhenCompatibilityCannotBeRead(t *testing.T) {
	// No go.mod for that controller-runtime: the pass reports the error
	// instead of merging or holding on a guess.
	f := newFake(PR{Number: 1, Labels: []string{DepsLabel}})
	f.diffs[1] = kubeBump
	f.files = map[string]string{"#1 operator/go.mod": operatorMod("v0.38.0", "v0.25.3")}

	outs, err := Run(f, Options{Required: required, Modules: f})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "kubernetes compatibility")
	assert.Empty(t, f.calls)
	assert.Empty(t, outs)
}

func TestRunNeverSkipsTheRuleForLackOfAReader(t *testing.T) {
	f := newFake(PR{Number: 1, Labels: []string{DepsLabel}})
	f.diffs[1] = kubeBump
	_, err := Run(f, Options{Required: required})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no module reader configured")
	assert.Empty(t, f.calls)
}

func TestReportBodyForIncompatible(t *testing.T) {
	body := ReportBody(Outcome{Action: ActionIncompatible, Detail: []string{"why"}})
	assert.Contains(t, body, "nothing to fix by hand")
	assert.Contains(t, body, "- why")
}

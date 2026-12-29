/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package depbot

import (
	"fmt"
	"strings"
)

// The Kubernetes libraries only work as a set. A controller-runtime release
// is built against one k8s.io minor, and the next minor regularly changes
// types that controller-runtime exposes, so the operator stops building its
// tests until controller-runtime publishes a release for it. Dependabot
// does not know that: it proposes the new k8s.io minor the day it appears.
//
// The compatibility rule recognizes that pull request before any CI is
// spent on it and says what it is waiting for. It clears by itself: when
// Dependabot adds a controller-runtime built for the new minor to the same
// pull request, the rule no longer objects.
const (
	// KubeManifest is the module whose build depends on the pairing.
	KubeManifest = "operator/go.mod"
	// KubeLeader is the module that decides which k8s.io minor works.
	KubeLeader = "sigs.k8s.io/controller-runtime"
)

// kubeFollowers are the libraries whose minor must not run ahead of the
// one the leader was built against, in the order the report lists them.
var kubeFollowers = []string{"k8s.io/api", "k8s.io/apimachinery", "k8s.io/client-go"}

// TouchesKubernetes reports whether the pull request moves a k8s.io
// library or controller-runtime, in either module: the operator builds the
// root module too, so a k8s.io bump there lands in the operator as well.
func (p Policy) TouchesKubernetes() bool {
	for _, b := range p.Bumps {
		if b.Kind != KindGoDirect && b.Kind != KindGoIndirect {
			continue
		}
		if b.Name == KubeLeader || strings.HasPrefix(b.Name, "k8s.io/") {
			return true
		}
	}
	return false
}

// goModRequires indexes the require entries of a whole go.mod file.
func goModRequires(content string) map[string]modLine {
	mods, _ := collectRequires(strings.Split(content, "\n"))
	return mods
}

// LeaderVersion returns the controller-runtime version a go.mod requires,
// or "" when it does not require it.
func LeaderVersion(manifest string) string {
	return goModRequires(manifest)[KubeLeader].version
}

// KubernetesCompat compares the k8s.io libraries a manifest requires with
// the ones its controller-runtime was built against (leaderGoMod is that
// release's own go.mod). It returns one objection per library whose minor
// is ahead, and nothing when the set is coherent or when there is nothing
// to compare.
func KubernetesCompat(manifest, leaderGoMod string) []string {
	have := goModRequires(manifest)
	leader := have[KubeLeader].version
	if leader == "" {
		return nil
	}
	built := goModRequires(leaderGoMod)
	var reasons []string
	for _, name := range kubeFollowers {
		h, okHave := parseVersion(have[name].version)
		b, okBuilt := parseVersion(built[name].version)
		if !okHave || !okBuilt {
			continue
		}
		if h.major > b.major || (h.major == b.major && h.minor > b.minor) {
			reasons = append(reasons, fmt.Sprintf(
				"%s: %s %s is ahead of %s %s, which is built for %s v%d.%d",
				KubeManifest, name, have[name].version, KubeLeader, leader, name, b.major, b.minor))
		}
	}
	return reasons
}

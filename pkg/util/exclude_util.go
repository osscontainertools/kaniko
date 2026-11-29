/*
Copyright 2026 OSS Container Tools

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package util

import (
	"fmt"
	"path/filepath"

	"github.com/moby/patternmatcher"
	"github.com/sirupsen/logrus"
)

// ExcludeMatcher is a compiled pattern matcher for COPY --exclude patterns.
// It wraps patternmatcher.PatternMatcher and applies patterns relative to the context root.
type ExcludeMatcher struct {
	patterns []string
	matcher  *patternmatcher.PatternMatcher
}

// NewExcludeMatcher creates a new exclude matcher from a list of resolved patterns.
// Patterns should already be resolved with environment variables.
func NewExcludeMatcher(patterns []string) (*ExcludeMatcher, error) {
	if len(patterns) == 0 {
		return &ExcludeMatcher{patterns: patterns}, nil
	}

	matcher, err := patternmatcher.New(patterns)
	if err != nil {
		return nil, fmt.Errorf("compiling exclude patterns: %w", err)
	}

	return &ExcludeMatcher{
		patterns: patterns,
		matcher:  matcher,
	}, nil
}

// Excludes returns true if the given path (relative to context root) matches any exclude pattern.
// Returns false if no patterns are configured.
func (em *ExcludeMatcher) Excludes(relPath string) bool {
	if em == nil || em.matcher == nil {
		return false
	}

	// Normalize path for matching
	relPath = filepath.Clean(relPath)
	if relPath == "." {
		return false
	}

	// Use the compiled matcher (deprecated Matches kept for compatibility)
	match, err := em.matcher.Matches(relPath) //nolint:staticcheck
	if err != nil {
		logrus.Errorf("Error matching exclude pattern for %s: %v", relPath, err)
		return false
	}
	return match
}

// ExcludesOrParentMatches returns true if the given path or any parent directory matches exclude patterns.
// This is useful for directory pruning, as excluding a parent means excluding all descendants.
// Returns false if no patterns are configured.
func (em *ExcludeMatcher) ExcludesOrParentMatches(relPath string) bool {
	if em == nil {
		return false
	}

	// Check the path itself
	if em.Excludes(relPath) {
		return true
	}

	// Check parent directories
	for dir := filepath.Dir(relPath); dir != "." && dir != ""; dir = filepath.Dir(dir) {
		if em.Excludes(dir) {
			return true
		}
	}

	return false
}

// ResolveExcludePatterns resolves environment variables in exclude patterns.
// Patterns are resolved without filepath processing (keep them as-is) so that
// wildcards and special characters are preserved for patternmatcher.
func ResolveExcludePatterns(patterns []string, envs []string) ([]string, error) {
	var resolved []string
	for _, pattern := range patterns {
		// Resolve environment variables while keeping pattern semantics intact.
		// Use ResolveVariables instead of ResolveEnvironmentReplacement to avoid
		// filepath.Clean which might alter pattern matching behavior.
		resolvedPattern, err := ResolveVariables(pattern, envs)
		if err != nil {
			return nil, fmt.Errorf("resolving exclude pattern %q: %w", pattern, err)
		}
		resolved = append(resolved, resolvedPattern)
		logrus.Debugf("Resolved exclude pattern %q to %q", pattern, resolvedPattern)
	}
	return resolved, nil
}

// CreateExcludeMatcherIfEnabled creates and compiles an ExcludeMatcher if the feature flag
// is enabled and patterns are provided. Returns nil if feature is disabled or no patterns.
func CreateExcludeMatcherIfEnabled(patterns []string, envs []string) (*ExcludeMatcher, error) {
	if len(patterns) == 0 {
		return nil, nil
	}

	resolvedPatterns, err := ResolveExcludePatterns(patterns, envs)
	if err != nil {
		return nil, err
	}

	matcher, err := NewExcludeMatcher(resolvedPatterns)
	if err != nil {
		return nil, err
	}

	logrus.Debugf("Exclude patterns: %v", resolvedPatterns)
	return matcher, nil
}

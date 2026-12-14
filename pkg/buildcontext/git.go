//go:build git

/*
Copyright 2018 Google LLC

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

package buildcontext

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/go-git/go-billy/v5/osfs"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/cache"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/go-git/go-git/v5/storage/filesystem"
	kConfig "github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
)

const (
	gitAuthUsernameEnvKey = "GIT_USERNAME"
	gitAuthPasswordEnvKey = "GIT_PASSWORD"
	gitAuthTokenEnvKey    = "GIT_TOKEN"
)

func init() {
	newGit = func(context string, opts BuildOptions) BuildContext { return &Git{context: context, opts: opts} }
}

// Git unifies calls to download and unpack the build context.
type Git struct {
	context string
	opts    BuildOptions
}

// UnpackTarFromBuildContext will provide the directory where Git Repository is Cloned
func (g *Git) UnpackTarFromBuildContext() (string, error) {
	directory := kConfig.BuildContextDir
	auth, err := getGitAuth()
	if err != nil {
		return directory, err
	}
	parts := strings.Split(g.context, "#")
	url := GitURL(g.context)
	options := git.CloneOptions{
		URL:               url,
		Auth:              auth,
		Progress:          os.Stdout,
		SingleBranch:      g.opts.GitSingleBranch,
		Depth:             g.opts.GitDepth,
		RecurseSubmodules: getRecurseSubmodules(g.opts.GitRecurseSubmodules),
		ShallowSubmodules: kConfig.FF.ShallowSubmodules && g.opts.GitDepth > 0,
		InsecureSkipTLS:   g.opts.InsecureSkipTLS,
	}
	var fetchRef string
	var checkoutRef string
	if len(parts) > 1 {
		if plumbing.IsHash(parts[1]) {
			// Commit SHA
			// Fetch the sha in case it is an ephemeral commit - ie. merged results pipeline
			fetchRef = parts[1]
			checkoutRef = fetchRef
		} else if strings.HasPrefix(parts[1], "refs/heads/") ||
			strings.HasPrefix(parts[0], "github.com/") && strings.HasPrefix(parts[1], "refs/pull/") ||
			strings.HasPrefix(parts[0], "gitlab.com/") && strings.HasPrefix(parts[1], "refs/merge-requests/") {
			// Full branch ref will be cloned directly
			// For github, pull-request refs can be cloned like branches directly
			// For gitlab, merge-request refs can be cloned like branches directly
			options.ReferenceName = plumbing.ReferenceName(parts[1])
		} else if strings.HasPrefix(parts[1], "refs/") {
			// Handle any non-branch refs separately. First, clone the repo HEAD, and
			// then fetch and check out the fetchRef.
			fetchRef = parts[1]
		} else {
			// Plain branch name like "main", will be cloned directly
			options.ReferenceName = plumbing.ReferenceName(parts[1])
		}
	}

	if branch := g.opts.GitBranch; branch != "" {
		ref, err := getGitReferenceName(directory, url, branch, auth)
		if err != nil {
			return directory, err
		}
		options.ReferenceName = ref
	}

	logrus.Debugf("Getting source from reference %s", options.ReferenceName)
	r, err := git.PlainClone(directory, false, &options)
	if err != nil {
		return directory, err
	}

	if fetchRef != "" {
		err = r.Fetch(&git.FetchOptions{
			RemoteName: "origin",
			Auth:       auth,
			RefSpecs:   []config.RefSpec{config.RefSpec(fetchRef + ":" + fetchRef)},
		})
		if err != nil && !errors.Is(err, git.NoErrAlreadyUpToDate) {
			return directory, err
		}
		if checkoutRef == "" {
			ref, err := r.Reference(plumbing.ReferenceName(fetchRef), true)
			if err != nil {
				return directory, err
			}
			checkoutRef = ref.Hash().String()
		}
	}

	if len(parts) > 2 {
		checkoutRef = parts[2]
	}
	if checkoutRef != "" {
		// ... retrieving the commit being pointed by HEAD
		_, err := r.Head()
		if err != nil {
			return directory, err
		}

		w, err := r.Worktree()
		if err != nil {
			return directory, err
		}

		// ... checking out to desired commit
		err = w.Checkout(&git.CheckoutOptions{
			Hash: plumbing.NewHash(checkoutRef),
		})
		if err != nil {
			return directory, err
		}
	}
	return directory, nil
}

func getGitReferenceName(directory string, url string, branch string, auth transport.AuthMethod) (plumbing.ReferenceName, error) {
	remote := git.NewRemote(
		filesystem.NewStorage(
			osfs.New(directory),
			cache.NewObjectLRUDefault(),
		),
		&config.RemoteConfig{
			URLs: []string{url},
		},
	)

	refs, err := remote.List(&git.ListOptions{
		Auth: auth,
	})
	if err != nil {
		return plumbing.HEAD, err
	}

	if ref := plumbing.NewBranchReferenceName(branch); gitRefExists(ref, refs) {
		return ref, nil
	}

	if ref := plumbing.NewTagReferenceName(branch); gitRefExists(ref, refs) {
		return ref, nil
	}

	return plumbing.HEAD, fmt.Errorf("invalid branch: %s", branch)
}

func gitRefExists(ref plumbing.ReferenceName, refs []*plumbing.Reference) bool {
	for _, ref2 := range refs {
		if ref.String() == ref2.Name().String() {
			return true
		}
	}
	return false
}

func getRecurseSubmodules(v bool) git.SubmoduleRescursivity {
	if v {
		return git.DefaultSubmoduleRecursionDepth
	}
	return git.NoRecurseSubmodules
}

// GitSecretFiles lists the files GIT_TOKEN_FILE and GIT_PASSWORD_FILE point at.
func GitSecretFiles() []string {
	var files []string
	for _, key := range []string{gitAuthTokenEnvKey, gitAuthPasswordEnvKey} {
		if path := os.Getenv(key + "_FILE"); path != "" {
			files = append(files, path)
		}
	}
	return files
}

// envOrFile reads key from the environment, or from the file named by key_FILE.
func envOrFile(key string) (string, error) {
	value := os.Getenv(key)
	path := os.Getenv(key + "_FILE")
	if path == "" {
		return value, nil
	}
	if value != "" {
		return "", fmt.Errorf("%s and %s_FILE are mutually exclusive", key, key)
	}
	contents, err := fs.ReadFile(util.FSys, path)
	if err != nil {
		return "", fmt.Errorf("reading %s_FILE: %w", key, err)
	}
	value = strings.TrimSpace(string(contents))
	if value == "" {
		return "", fmt.Errorf("%s_FILE %s is empty", key, path)
	}
	return value, nil
}

func getGitAuth() (transport.AuthMethod, error) {
	username := os.Getenv(gitAuthUsernameEnvKey)
	password, err := envOrFile(gitAuthPasswordEnvKey)
	if err != nil {
		return nil, err
	}
	token, err := envOrFile(gitAuthTokenEnvKey)
	if err != nil {
		return nil, err
	}
	if token != "" {
		username = token
		password = ""
	}
	if username != "" || password != "" {
		return &http.BasicAuth{
			Username: username,
			Password: password,
		}, nil
	}
	return nil, nil
}

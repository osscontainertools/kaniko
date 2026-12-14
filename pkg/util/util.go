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

package util

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"math"
	"os"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/minio/highwayhash"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/sirupsen/logrus"
	"github.com/zeebo/blake3"
	"golang.org/x/sys/unix"
)

var ErrNotSupportedPlatform = errors.New("platform and architecture is not supported")

const (
	securityCapabilityXattr = "security.capability"
)

var copyBufPool = sync.Pool{
	New: func() any {
		b := make([]byte, 320*1024)
		return &b
	},
}

// Hasher returns a hash function, used in snapshotting to determine if a file has changed.
// With FF_KANIKO_STAT_HASH_CACHE it remembers the hash of each regular file under
// its stat key and only reads the files whose key changed, see statHashCache.
// The flag is read once, here.
func Hasher() func(string) (string, error) {
	key := make([]byte, highwayhash.Size)
	if config.FF.StatHashCache {
		return newStatHashCache(func(p string, fi os.FileInfo) (string, error) {
			return hashFileInfo(p, fi, key, &copyBufPool)
		}, time.Now, StatHashCacheRacyWindow).Hash
	}
	hasher := func(p string) (string, error) {
		fi, err := os.Lstat(p)
		if err != nil {
			return "", err
		}
		return hashFileInfo(p, fi, key, &copyBufPool)
	}
	return hasher
}

// hashFileInfo is the hash of Hasher for p, whose Lstat is fi: mode, mtime,
// uid and gid from fi, then the security.capability xattr and the content of a
// regular file, or the target of a symlink.
func hashFileInfo(p string, fi os.FileInfo, key []byte, pool *sync.Pool) (string, error) {
	h, _ := highwayhash.New(key)
	h.Write([]byte(fi.Mode().String()))
	h.Write([]byte(fi.ModTime().String()))

	h.Write([]byte(strconv.FormatUint(uint64(fi.Sys().(*syscall.Stat_t).Uid), 36)))
	h.Write([]byte(","))
	h.Write([]byte(strconv.FormatUint(uint64(fi.Sys().(*syscall.Stat_t).Gid), 36)))

	if fi.Mode().IsRegular() {
		capability, err := Lgetxattr(p, "security.capability")
		// A cached hash must not miss the capability, an uncached one keeps hashing without it.
		if err != nil && config.FF.StatHashCache {
			return "", err
		}
		if capability != nil {
			h.Write(capability)
		}
		f, err := FSys.Open(p)
		if err != nil {
			return "", err
		}
		defer f.Close()
		buf := pool.Get().(*[]byte)
		defer pool.Put(buf)
		// hide f's WriterTo, otherwise CopyBuffer ignores buf
		if _, err := io.CopyBuffer(h, struct{ io.Reader }{f}, *buf); err != nil {
			return "", err
		}
	} else if fi.Mode()&os.ModeSymlink == os.ModeSymlink {
		linkPath, err := os.Readlink(p)
		if err != nil {
			return "", err
		}
		h.Write([]byte(linkPath))
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

var blake3Pool = sync.Pool{New: func() any { return blake3.New() }}

// CacheHasher takes into account everything the regular hasher does except for mtime
func CacheHasher() func(string) (string, error) {
	hasher := func(p string) (string, error) {
		var h hash.Hash
		if config.FF.CacheHashBlake3 {
			h = blake3Pool.Get().(hash.Hash)
			h.Reset()
			defer blake3Pool.Put(h)
		} else {
			h = md5.New()
		}
		fi, err := os.Lstat(p)
		if err != nil {
			return "", err
		}
		h.Write([]byte(fi.Mode().String()))

		h.Write([]byte(strconv.FormatUint(uint64(fi.Sys().(*syscall.Stat_t).Uid), 36)))
		h.Write([]byte(","))
		h.Write([]byte(strconv.FormatUint(uint64(fi.Sys().(*syscall.Stat_t).Gid), 36)))

		if fi.Mode().IsRegular() {
			f, err := FSys.Open(p)
			if err != nil {
				return "", err
			}
			defer f.Close()
			buf := copyBufPool.Get().(*[]byte)
			defer copyBufPool.Put(buf)
			// hide f's WriterTo, otherwise CopyBuffer ignores buf
			if _, err := io.CopyBuffer(h, struct{ io.Reader }{f}, *buf); err != nil {
				return "", err
			}
		} else if fi.Mode()&os.ModeSymlink == os.ModeSymlink {
			linkPath, err := os.Readlink(p)
			if err != nil {
				return "", err
			}
			h.Write([]byte(linkPath))
		}

		return hex.EncodeToString(h.Sum(nil)), nil
	}
	return hasher
}

// MtimeHasher returns a hash function, which only looks at mtime to determine if a file has changed.
// Note that the mtime can lag, so it's possible that a file will have changed but the mtime may look the same.
func MtimeHasher() func(string) (string, error) {
	hasher := func(p string) (string, error) {
		h := md5.New()
		fi, err := os.Lstat(p)
		if err != nil {
			return "", err
		}
		h.Write([]byte(fi.ModTime().String()))
		return hex.EncodeToString(h.Sum(nil)), nil
	}
	return hasher
}

// RedoHasher returns a hash function, which looks at mtime, size, filemode, owner uid and gid
// Note that the mtime can lag, so it's possible that a file will have changed but the mtime may look the same.
func RedoHasher() func(string) (string, error) {
	hasher := func(p string) (string, error) {
		h := md5.New()
		fi, err := os.Lstat(p)
		if err != nil {
			return "", err
		}

		if logrus.IsLevelEnabled(logrus.DebugLevel) {
			logrus.Debugf("Hash components for file: %s, mode: %s, mtime: %s, size: %s, user-id: %s, group-id: %s",
				p, []byte(fi.Mode().String()), []byte(fi.ModTime().String()),
				[]byte(strconv.FormatInt(fi.Size(), 16)), []byte(strconv.FormatUint(uint64(fi.Sys().(*syscall.Stat_t).Uid), 36)),
				[]byte(strconv.FormatUint(uint64(fi.Sys().(*syscall.Stat_t).Gid), 36)))
		}

		h.Write([]byte(fi.Mode().String()))
		h.Write([]byte(fi.ModTime().String()))
		h.Write([]byte(strconv.FormatInt(fi.Size(), 16)))
		h.Write([]byte(strconv.FormatUint(uint64(fi.Sys().(*syscall.Stat_t).Uid), 36)))
		h.Write([]byte(","))
		h.Write([]byte(strconv.FormatUint(uint64(fi.Sys().(*syscall.Stat_t).Gid), 36)))

		return hex.EncodeToString(h.Sum(nil)), nil
	}
	return hasher
}

// SHA256 returns the shasum of the contents of r
func SHA256(r io.Reader) (string, error) {
	hasher := sha256.New()
	_, err := io.Copy(hasher, r)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(make([]byte, 0, hasher.Size()))), nil
}

type retryFunc func() error

// Retry retries an operation
func Retry(operation retryFunc, retryCount int, initialDelayMilliseconds int) error {
	err := operation()
	for i := 0; err != nil && i < retryCount; i++ {
		sleepDuration := time.Millisecond * time.Duration(int(math.Pow(2, float64(i)))*initialDelayMilliseconds)
		logrus.Warnf("Retrying operation after %s due to %v", sleepDuration, err)
		time.Sleep(sleepDuration)
		err = operation()
	}

	return err
}

// Retry retries an operation with a return value
func RetryWithResult[T any](operation func() (T, error), retryCount int, initialDelayMilliseconds int) (result T, err error) {
	result, err = operation()
	if err == nil {
		return result, nil
	}
	for i := range retryCount {
		sleepDuration := time.Millisecond * time.Duration(int(math.Pow(2, float64(i)))*initialDelayMilliseconds)
		logrus.Warnf("Retrying operation after %s due to %v", sleepDuration, err)
		time.Sleep(sleepDuration)

		result, err = operation()
		if err == nil {
			return result, nil
		}
	}

	return result, fmt.Errorf("unable to complete operation after %d attempts, last error: %w", retryCount, err)
}

func Lgetxattr(path string, attr string) ([]byte, error) {
	// Start with a 128 length byte array
	dest := make([]byte, 128)
	sz, errno := unix.Lgetxattr(path, attr, dest)

	for errors.Is(errno, unix.ERANGE) {
		// Buffer too small, use zero-sized buffer to get the actual size
		sz, errno = unix.Lgetxattr(path, attr, []byte{})
		if errno != nil {
			return nil, errno
		}
		dest = make([]byte, sz)
		sz, errno = unix.Lgetxattr(path, attr, dest)
	}

	switch {
	case errors.Is(errno, unix.ENODATA),
		errors.Is(errno, syscall.EOPNOTSUPP),
		errors.Is(errno, ErrNotSupportedPlatform):
		return nil, nil
	case errno != nil:
		return nil, errno
	}

	return dest[:sz], nil
}

func Lsetxattr(path string, attr string, data []byte, flags int) error {
	return unix.Lsetxattr(path, attr, data, flags)
}

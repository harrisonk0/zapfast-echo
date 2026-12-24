package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

const profileName = "profile-auto-v1"

func privateDir(path string) error {
	if err := os.Mkdir(path, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !st.IsDir() || st.Mode().Perm() != 0700 || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		return errors.New("ZapFast profile is not an owner-only directory")
	}
	return nil
}

func profileSecret(profile string) ([]byte, error) {
	const name = "unlock.seed"
	path := filepath.Join(profile, name)
	var seed [32]byte
	defer clear(seed[:])
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if errors.Is(err, syscall.ENOENT) {
		// A missing seed is only initial setup if no persistent keyring exists.
		if _, e := os.Lstat(filepath.Join(profile, "data", "keyrings")); !errors.Is(e, os.ErrNotExist) {
			return nil, errors.New("ZapFast profile's unlock seed is missing; the keyring was not changed")
		}
		if _, e := rand.Read(seed[:]); e != nil {
			return nil, e
		}
		tmp, e := os.CreateTemp(profile, ".seed-")
		if e != nil {
			return nil, e
		}
		defer os.Remove(tmp.Name())
		if _, e = tmp.Write(seed[:]); e != nil {
			tmp.Close()
			return nil, e
		}
		if e = tmp.Sync(); e != nil {
			tmp.Close()
			return nil, e
		}
		if e = tmp.Close(); e != nil {
			return nil, e
		}
		// Commit before allowing the provider to create a protected keyring.
		if e = os.Link(tmp.Name(), path); e != nil {
			return nil, e
		}
		d, e := os.Open(profile)
		if e != nil {
			return nil, e
		}
		e = d.Sync()
		d.Close()
		if e != nil {
			return nil, e
		}
	} else if err != nil {
		return nil, err
	} else {
		f := os.NewFile(uintptr(fd), path)
		defer f.Close()
		st, e := f.Stat()
		if e != nil {
			return nil, e
		}
		if !st.Mode().IsRegular() || st.Mode().Perm() != 0600 || st.Size() != int64(len(seed)) || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
			return nil, errors.New("ZapFast profile's unlock seed has invalid permissions or size")
		}
		if _, e = io.ReadFull(f, seed[:]); e != nil {
			return nil, e
		}
	}
	h := hmac.New(sha256.New, seed[:])
	h.Write([]byte("ZapFast Echo local GNOME Keyring passphrase v1"))
	sum := h.Sum(nil)
	defer clear(sum)
	secret := make([]byte, hex.EncodedLen(len(sum)))
	hex.Encode(secret, sum)
	return secret, nil
}

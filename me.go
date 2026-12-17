package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
)

type meInfo struct {
	Email     string  `json:"email"`
	SSHPubkey *string `json:"ssh_pubkey"`
	Quota     int     `json:"quota"`
}

func getMe(a api) (*meInfo, error) {
	resp, data, err := a.do("GET", "/v1/me", nil)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, mapped(resp, data)
	}
	var me meInfo
	if err := json.Unmarshal(data, &me); err != nil {
		return nil, err
	}
	return &me, nil
}

// cmdMe renders the profile as the D field block — email, quota,
// pubkey, the same shape zert status learned. The rows and coloring
// live in the style module; the sanitize-before-compose order is this
// command's one law.
func cmdMe([]string) error {
	_, a := requireLogin()
	me, err := getMe(a)
	if err != nil {
		return err
	}
	pub := "none"
	if me.SSHPubkey != nil && *me.SSHPubkey != "" {
		pub = sanitize(*me.SSHPubkey)
	}
	// the field block, the shape zert status learned: the value is
	// sanitized before the block composes around it — the block never
	// wraps unsanitized server bytes
	fmt.Println(fieldRow("email", sanitize(me.Email)))
	fmt.Println(fieldRow("quota", strconv.Itoa(me.Quota)))
	fmt.Println(fieldRow("pubkey", pub))
	return nil
}

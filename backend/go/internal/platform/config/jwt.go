package config

import (
	"encoding/hex"
	"errors"
	"os"
	"strings"
)

type JWT struct{ Active, Previous string }

func (j JWT) Keys() (map[string][]byte, error) {
	keys := make(map[string][]byte)
	for name, id := range map[string]string{"jwt_key": j.Active, "jwt_previous": j.Previous} {
		if name == "jwt_previous" && id == "" {
			continue
		}
		raw, err := os.ReadFile("/run/secrets/" + name)
		key, decode := hex.DecodeString(strings.TrimSpace(string(raw)))
		if err != nil || decode != nil || len(key) != 32 || id == "" || len(id) > 64 || keys[id] != nil {
			return nil, errors.New("invalid signing configuration")
		}
		keys[id] = key
	}
	return keys, nil
}

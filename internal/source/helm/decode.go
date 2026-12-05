package helm

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"time"
)

// releaseDoc is the only part of a Helm release secret this tool keeps.
// There is no field for values, manifests, or config. Unknown JSON is dropped.
type releaseDoc struct {
	Name      string `json:"name"`
	Version   int    `json:"version"`
	Namespace string `json:"namespace"`
	Info      struct {
		Status        string    `json:"status"`
		LastDeployed  time.Time `json:"last_deployed"`
		FirstDeployed time.Time `json:"first_deployed"`
	} `json:"info"`
	Chart struct {
		Metadata struct {
			Name       string `json:"name"`
			Version    string `json:"version"`
			AppVersion string `json:"appVersion"`
		} `json:"metadata"`
	} `json:"chart"`
}

func decodeRelease(raw []byte) (releaseDoc, error) {
	payload, err := unpack(raw)
	if err != nil {
		return releaseDoc{}, err
	}
	var doc releaseDoc
	if err := json.Unmarshal(payload, &doc); err != nil {
		return releaseDoc{}, fmt.Errorf("helm release json: %w", err)
	}
	return doc, nil
}

func unpack(raw []byte) ([]byte, error) {
	cur := raw
	for i := 0; i < 3; i++ {
		if bytes.HasPrefix(cur, []byte{0x1f, 0x8b}) {
			return gunzip(cur)
		}
		decoded, err := base64.StdEncoding.DecodeString(string(bytes.TrimSpace(cur)))
		if err != nil {
			return nil, fmt.Errorf("helm release is not gzip or base64")
		}
		cur = decoded
	}
	return nil, fmt.Errorf("helm release is not gzip or base64")
}

func gunzip(b []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	out, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return out, nil
}

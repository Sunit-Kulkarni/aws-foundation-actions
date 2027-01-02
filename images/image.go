package images

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// The media types of an image as the Open Container Initiative writes one.
const (
	manifestType = "application/vnd.oci.image.manifest.v1+json"
	configType   = "application/vnd.oci.image.config.v1+json"
	layerType    = "application/vnd.oci.image.layer.v1.tar+gzip"
)

// Image is an image of one layer: what a push uploads.
type Image struct {
	Config, Layer []byte
}

// small returns an image with one empty layer. It is the same image every
// time for the same note, so that a run after the first uploads nothing
// new. A note makes it another image: a different one under the same tag
// is how a tag is tried.
func small(note string) Image {
	var archive, layer bytes.Buffer
	_ = tar.NewWriter(&archive).Close()
	compressed := gzip.NewWriter(&layer)
	_, _ = compressed.Write(archive.Bytes())
	_ = compressed.Close()
	config, _ := json.Marshal(map[string]any{
		"architecture": "arm64", "os": "linux",
		"config": map[string]any{"Labels": map[string]string{"trial": "A trial of what a push role may do. Safe to delete." + note}},
		"rootfs": map[string]any{"type": "layers", "diff_ids": []string{digest(archive.Bytes())}},
	})
	return Image{Config: config, Layer: layer.Bytes()}
}

// manifest is what names the image's parts.
func (i Image) manifest() []byte {
	part := func(mediaType string, content []byte) map[string]any {
		return map[string]any{"mediaType": mediaType, "digest": digest(content), "size": len(content)}
	}
	written, _ := json.Marshal(map[string]any{
		"schemaVersion": 2, "mediaType": manifestType,
		"config": part(configType, i.Config), "layers": []any{part(layerType, i.Layer)},
	})
	return written
}

// digest is what a registry names the image by.
func (i Image) digest() string { return digest(i.manifest()) }

func digest(content []byte) string {
	sum := sha256.Sum256(content)
	return "sha256:" + hex.EncodeToString(sum[:])
}

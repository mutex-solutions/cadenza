package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// FileURLToSpec converts the use case's FileURL to the contract's.
func FileURLToSpec(v files.FileURL) spec.FileURL {
	return spec.FileURL(v)
}

// UploadToSpec converts the use case's Upload to the contract's.
func UploadToSpec(v files.Upload) spec.Upload {
	return spec.Upload(v)
}

// UploadResponseToSpec converts the use case's UploadResponse to the contract's.
func UploadResponseToSpec(v files.UploadResponse) spec.UploadResponse {
	return spec.UploadResponse{
		Uploads:  mapSlice(v.Uploads, UploadToSpec),
		Existing: v.Existing,
	}
}

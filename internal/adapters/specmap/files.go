package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// FileURLFromSpec converts the contract's FileURL to the use case's.
func FileURLFromSpec(v spec.FileURL) files.FileURL {
	return files.FileURL(v)
}

// FileURLToSpec converts the use case's FileURL to the contract's.
func FileURLToSpec(v files.FileURL) spec.FileURL {
	return spec.FileURL(v)
}

// UploadFromSpec converts the contract's Upload to the use case's.
func UploadFromSpec(v spec.Upload) files.Upload {
	return files.Upload(v)
}

// UploadToSpec converts the use case's Upload to the contract's.
func UploadToSpec(v files.Upload) spec.Upload {
	return spec.Upload(v)
}

// UploadResponseFromSpec converts the contract's UploadResponse to the use case's.
func UploadResponseFromSpec(v spec.UploadResponse) files.UploadResponse {
	return files.UploadResponse{
		Uploads:  mapSlice(v.Uploads, UploadFromSpec),
		Existing: v.Existing,
	}
}

// UploadResponseToSpec converts the use case's UploadResponse to the contract's.
func UploadResponseToSpec(v files.UploadResponse) spec.UploadResponse {
	return spec.UploadResponse{
		Uploads:  mapSlice(v.Uploads, UploadToSpec),
		Existing: v.Existing,
	}
}

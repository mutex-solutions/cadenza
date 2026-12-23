package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
)

// ExportFileInputFromSpec converts the contract's ExportFileInput to the use case's.
func ExportFileInputFromSpec(v spec.ExportFileInput) fileshare.ExportFileInput {
	return fileshare.ExportFileInput(v)
}

// ExportFileOutputToSpec converts the use case's ExportFileOutput to the contract's.
func ExportFileOutputToSpec(v fileshare.ExportFileOutput) spec.ExportFileOutput {
	return spec.ExportFileOutput(v)
}

// FileSenderToSpec converts the use case's FileSender to the contract's.
func FileSenderToSpec(v fileshare.FileSender) spec.FileSender {
	return spec.FileSender(v)
}

// HaveFileToSpec converts the use case's HaveFile to the contract's.
func HaveFileToSpec(v fileshare.HaveFile) spec.HaveFile {
	return spec.HaveFile(v)
}

// OpenFileInputFromSpec converts the contract's OpenFileInput to the use case's.
func OpenFileInputFromSpec(v spec.OpenFileInput) fileshare.OpenFileInput {
	return fileshare.OpenFileInput(v)
}

// OpenFileOutputToSpec converts the use case's OpenFileOutput to the contract's.
func OpenFileOutputToSpec(v fileshare.OpenFileOutput) spec.OpenFileOutput {
	return spec.OpenFileOutput{
		Status:     v.Status,
		Title:      v.Title,
		Version:    v.Version,
		Files:      v.Files,
		Sender:     FileSenderToSpec(v.Sender),
		ArtifactID: v.ArtifactID,
		Have:       mapPtr(v.Have, HaveFileToSpec),
	}
}

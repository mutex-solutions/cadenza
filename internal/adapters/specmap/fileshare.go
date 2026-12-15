package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
)

// ExportFileInputFromSpec converts the contract's ExportFileInput to the use case's.
func ExportFileInputFromSpec(v spec.ExportFileInput) fileshare.ExportFileInput {
	return fileshare.ExportFileInput(v)
}

// ExportFileInputToSpec converts the use case's ExportFileInput to the contract's.
func ExportFileInputToSpec(v fileshare.ExportFileInput) spec.ExportFileInput {
	return spec.ExportFileInput(v)
}

// ExportFileOutputFromSpec converts the contract's ExportFileOutput to the use case's.
func ExportFileOutputFromSpec(v spec.ExportFileOutput) fileshare.ExportFileOutput {
	return fileshare.ExportFileOutput(v)
}

// ExportFileOutputToSpec converts the use case's ExportFileOutput to the contract's.
func ExportFileOutputToSpec(v fileshare.ExportFileOutput) spec.ExportFileOutput {
	return spec.ExportFileOutput(v)
}

// FileSenderFromSpec converts the contract's FileSender to the use case's.
func FileSenderFromSpec(v spec.FileSender) fileshare.FileSender {
	return fileshare.FileSender(v)
}

// FileSenderToSpec converts the use case's FileSender to the contract's.
func FileSenderToSpec(v fileshare.FileSender) spec.FileSender {
	return spec.FileSender(v)
}

// OpenFileInputFromSpec converts the contract's OpenFileInput to the use case's.
func OpenFileInputFromSpec(v spec.OpenFileInput) fileshare.OpenFileInput {
	return fileshare.OpenFileInput(v)
}

// OpenFileInputToSpec converts the use case's OpenFileInput to the contract's.
func OpenFileInputToSpec(v fileshare.OpenFileInput) spec.OpenFileInput {
	return spec.OpenFileInput(v)
}

// OpenFileOutputFromSpec converts the contract's OpenFileOutput to the use case's.
func OpenFileOutputFromSpec(v spec.OpenFileOutput) fileshare.OpenFileOutput {
	return fileshare.OpenFileOutput{
		Status:     v.Status,
		Title:      v.Title,
		Version:    v.Version,
		Files:      v.Files,
		Sender:     FileSenderFromSpec(v.Sender),
		ArtifactID: v.ArtifactID,
	}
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
	}
}

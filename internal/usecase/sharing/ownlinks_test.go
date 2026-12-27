package sharing_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/linkbase"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// addressedFiles gives links at the address the request set for them, as storage on disk does.
type addressedFiles struct{ sharing.Files }

func (addressedFiles) CopyDownloads(ctx context.Context, _ kernel.OwnerID, refs []media.FileRef, _ []int) ([]files.FileURL, error) {
	urls := make([]files.FileURL, len(refs))
	for i, r := range refs {
		urls[i].URL = linkbase.Files(ctx) + "/blob/" + r.SHA256
	}
	return urls, nil
}

// The server reads the files it copies through its own links: a request must not send it to another address.
func TestCopyingFilesIgnoresTheAddressOfTheRequest(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: "https://host.test", Key: sharingdomain.PrefixHostKey + "k"})
	must(t, err)
	remote := &recordingRemote{}
	svc := sharing.NewService(sharing.Deps{Store: f.Store.Sharing(), Artifacts: f.Library, Files: addressedFiles{f.Files}, Remote: remote,
		Renderer: testkit.Markdown{}, Mailer: f.Mail, Accounts: f.Accounts, Clock: f.Clock, Publisher: f.Bus,
		BaseURL: f.BaseURL, Invites: sharingdomain.InviteRules{}, AllowLoopback: true})
	_, err = svc.Publish(linkbase.WithFiles(ctx, "http://10.0.0.5"), f.ana, f.artifact, sharing.PublishInput{HostID: h.ID, Version: 1})
	must(t, err)
	if len(remote.files) == 0 {
		t.Fatal("no file was copied")
	}
	for _, file := range remote.files {
		if want := "/blob/" + file.Ref.SHA256; file.URL != want {
			t.Errorf("the server reads the file at %s, want its own %s", file.URL, want)
		}
	}
}

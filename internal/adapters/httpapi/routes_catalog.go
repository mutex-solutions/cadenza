package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// catalogRoutes list, read and add templates.
func (a *API) catalogRoutes() map[string]handler {
	return map[string]handler{

		"catalog": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			q := r.URL.Query()
			return respond(w)(specmap.Result(specmap.CatalogListToSpec)(a.d.Catalog.Browse(r.Context(), p.Owner, catalog.Query{Q: q.Get("q"), Kind: q.Get("kind"), Group: q.Get("group")})))
		},
		"catalog-item": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			version, err := queryNumber(r.URL.Query(), "version")
			if err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.CatalogItemToSpec)(a.d.Catalog.ItemWithVersion(r.Context(), p.Owner, r.PathValue("kind"), r.PathValue("name"), version)))
		},
		"catalog-use": a.changeCatalog("use"), "catalog-delete": a.changeCatalog("delete"), "catalog-restore": a.changeCatalog("restore"), "catalog-discard": a.changeCatalog("discard"),
		"catalog-check": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.CatalogPasteInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return ok(w, specmap.CatalogCheckToSpec(a.d.Catalog.CheckPaste(r.Context(), p.Owner, in.Text, in.Name, in.Title)))
		},
		"catalog-save": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.CatalogPasteInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return created(w)(specmap.Result(specmap.MakeTemplateOutputToSpec)(a.d.Catalog.Save(r.Context(), p.Owner, "pasted", []byte(in.Text), in.Name, in.Title)))
		},
		"page-preview": a.previewPage,

		"page-new":  a.newPage,
		"page-save": a.savePage,
		"block-fill": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.BlockFillInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(a.d.Library.FillBlock(r.Context(), p.Owner, r.PathValue("name"), in.Data))
		},
		"templates": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := a.d.Catalog.List(r.Context(), p.Owner)
			if err != nil {
				return err
			}
			return ok(w, specmap.TemplateListToSpec(out))
		},
		"template": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := a.d.Catalog.Get(r.Context(), p.Owner, r.PathValue("name"))
			if err != nil {
				return err
			}
			return ok(w, specmap.TemplateInfoToSpec(out))
		},
		"add-template": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.MakeTemplateInput
			if err := decode(r, &in); err != nil {
				return err
			}
			var out catalog.MakeTemplateOutput
			var err error
			if p.Role == accessdomain.RoleSession {
				out, err = a.d.Catalog.MakeAsAgent(r.Context(), p.Owner, p.SessionID, in.Definition)
			} else {
				out, err = a.d.Catalog.Make(r.Context(), p.Owner, catalogdomain.SourceOwner, in.Definition)
			}
			if err != nil {
				return err
			}
			return writeJSON(w, http.StatusCreated, specmap.MakeTemplateOutputToSpec(out))
		},
	}
}

func (a *API) changeCatalog(action string) handler {
	return func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
		var in spec.CatalogUseInput
		if action == "use" {
			if err := decode(r, &in); err != nil {
				return err
			}
		}
		return done(w, a.d.Catalog.Change(r.Context(), p.Owner, r.PathValue("kind"), r.PathValue("name"), action, in.Version))
	}
}

func (a *API) savePage(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in spec.PageSaveInput
	if err := decode(r, &in); err != nil {
		return err
	}
	change := library.PageChange{SaveID: in.SaveID, BaseVersion: in.BaseVersion, Data: in.Data}
	if in.Add != nil {
		if len(in.Data) > 0 {
			return kernel.Invalid("send data or add, not both")
		}
		change.Block, change.At, change.Data, change.Add = in.Add.Block, in.Add.At, in.Add.Data, true
	}
	return respond(w)(specmap.Result(specmap.NoteSavedToSpec)(a.d.Library.SavePage(r.Context(), p.Owner, r.PathValue("id"), change)))
}

func (a *API) newPage(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in spec.PageNewInput
	if err := decode(r, &in); err != nil {
		return err
	}
	up := library.UploadArtifactInput{Title: in.Title, RetryID: in.RetryID, Rule: in.Rule, MachineID: in.MachineID}
	up.SayHidden(in.Hidden)
	up.ClientID, up.ClientName = p.Client()
	return created(w)(specmap.Result(specmap.PublishOutputToSpec)(a.d.Library.NewPage(r.Context(), p.Owner, up, in.Template, in.Data)))
}

func (a *API) previewPage(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in spec.PagePreviewInput
	if err := decode(r, &in); err != nil {
		return err
	}
	out, err := a.d.Catalog.Fill(r.Context(), p.Owner, in.Template, in.Data)
	if err != nil {
		return err
	}
	return ok(w, spec.PagePreview{View: out.View, HTML: out.HTML})
}

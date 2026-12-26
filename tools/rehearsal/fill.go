package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	workers     = 12
	computers   = 2
	perComputer = 6
	// removedLongAgo is past the seven days a removed copy keeps its content.
	removedLongAgo = 9 * 24 * time.Hour
)

var titles = []string{
	"Kế hoạch ra mắt tháng %d", "Báo cáo doanh thu quý %d – bản nháp", "Checkout redesign, round %d", "Đổi giao diện trang thanh toán số %d",
	"Sửa lỗi đăng nhập trên điện thoại (lần %d) 🚀", "خطة الإطلاق %d", "日本語のリリースノート %d", "Ghi chú họp nhóm %d: ai làm gì, khi nào, và vì sao việc này phải xong trước Tết Nguyên Đán năm sau",
	"API <webhook> & retries #%d", "Tổng hợp phản hồi của khách hàng %d",
}

func title(i int) string { return fmt.Sprintf(titles[i%len(titles)], i) }

func text(i int) string {
	return fmt.Sprintf("Nội dung số %d (%s). Việc đã xong: **đổi nút**, sửa chữ, thử trên điện thoại.\n\n- [x] Gửi bản nháp\n- [ ] Chờ duyệt\n\n| Mục | Số |\n|---|---|\n| Đơn | %d |\n", i, markOf(i), i*7)
}

// fill makes the server look used: every kind of thing, about r.artifacts of them.
func (r *run) fill(ctx context.Context) {
	r.signUpAll(ctx)
	owner := r.people[0]
	for i, who := range r.people {
		for m := range computers {
			machine := r.pair(ctx, who, fmt.Sprintf("máy-%s-%d", who.handle, m+1))
			for s := range perComputer {
				r.session(ctx, who, machine, m*perComputer+s, []string{"claude-code", "codex", "gemini", ""}[s%4])
			}
		}
		r.phone(ctx, who, fmt.Sprintf("push-token-%d", i))
	}
	r.do(ctx, r.people[1].token, "POST", "/access/level", obj{"level": 4})
	r.do(ctx, r.people[3].token, "POST", "/access/level", obj{"level": 1})
	each(r.artifacts, func(i int) {
		// The owner has two fifths of everything, the others share the rest.
		who := owner
		if i%5 > 1 {
			who = r.people[1+(i/5)%(len(r.people)-1)]
		}
		r.artifact(ctx, who, i)
	})
	r.shareAll(ctx)
	r.fillNotes(ctx)
	r.fillByCLI(ctx)
	// Last: from here on the owner's password alone does not sign in.
	r.addPasskey(ctx, owner)
	r.report.say("%d people, %d agent sessions, %d artifacts asked for on top of the mock world, %d drafts, %d open questions, %d replies no agent has read, %d public links, %d phones",
		len(r.people), len(r.people)*computers*perComputer, r.artifacts, len(r.drafts), len(r.open), len(r.waiting), len(r.links), len(r.phones))
}

var filling sync.Mutex // guards what fill writes down on the run and its people

// artifact makes one, of a kind and in a state that i decides.
func (r *run) artifact(ctx context.Context, who *person, i int) {
	id := ""
	switch i / 5 % 10 {
	case 0, 1:
		id = r.canvas(ctx, who, i)
	case 2:
		id = r.upload(ctx, who, i)
	default:
		id = r.post(ctx, who, i)
	}
	if id == "" {
		return
	}
	filling.Lock()
	who.made = append(who.made, id)
	filling.Unlock()
	r.state(ctx, who, id, i)
	r.remember(who, id, i)
}

// post is an agent's work: one to three versions, often with a question or a comment.
func (r *run) post(ctx context.Context, who *person, i int) string {
	a := who.agents[i/7%len(who.agents)]
	in := obj{"title": title(i), "summary": "Vòng 1: " + title(i), "new_thread": true, "retry_id": fmt.Sprintf("bulk-%d-1", i), "attachments": r.attachment(ctx, a, i)}
	out := r.do(ctx, a.key, "POST", "/posts", in)
	thread, post := out.str("thread"), out.str("post")
	for v := 2; v <= 1+i%3; v++ {
		delete(in, "new_thread")
		in["thread_id"], in["retry_id"], in["summary"] = thread, fmt.Sprintf("bulk-%d-%d", i, v), fmt.Sprintf("Vòng %d: %s", v, title(i))
		post = r.do(ctx, a.key, "POST", "/posts", in).str("post")
	}
	if post == "" {
		return ""
	}
	if i%4 == 0 {
		r.ask(ctx, who, a, question{thread: thread, id: post}, i)
	}
	if i%6 == 0 {
		r.wrote(a, r.do(ctx, who.token, "POST", "/replies", obj{"post_id": post, "kind": "comment", "text": fmt.Sprintf("Góp ý %d: chữ **đậm** hơn", i),
			"spot": obj{"attachment": 0}}))
	}
	return thread
}

func (r *run) attachment(ctx context.Context, a *agent, i int) []obj {
	switch i % 4 {
	case 0:
		return []obj{{"template": "plan", "data": obj{"goal": title(i), "steps": []obj{{"text": "Bước một", "done": true}, {"text": "Bước hai", "done": false}}, "risks": []string{"Chậm một tuần"}}}}
	case 1:
		return []obj{{"file": r.file(ctx, a.key, fmt.Sprintf("ghi-chú-%d.md", i), "application/octet-stream", []byte("# "+title(i)+"\n\n"+text(i)))}}
	case 3:
		return []obj{{"file": r.file(ctx, a.key, fmt.Sprintf("trang-%d.html", i), "text/html", fmt.Appendf(nil, "<!doctype html><title>%d</title><h1>Bảng %d</h1><table><tr><td>Đơn</td></tr></table>", i, i))}}
	default:
		return []obj{{"template": "progress", "data": obj{"summary": text(i)}}}
	}
}

// file stores a file and returns what names it in posts and drafts.
func (r *run) file(ctx context.Context, token, name, kind string, data []byte) obj {
	sum := sha256.Sum256(data)
	ref := obj{"sha256": hex.EncodeToString(sum[:]), "size": len(data), "type": kind, "name": name}
	for _, up := range r.do(ctx, token, "POST", "/uploads", obj{"files": []obj{ref}}).list("uploads") {
		r.report.failed(r.put(ctx, up, data), "store a file")
	}
	return ref
}

// ask leaves a question open, answered and not read, or answered and read.
func (r *run) ask(ctx context.Context, who *person, a *agent, about question, i int) {
	in := obj{"thread_id": about.thread, "post_id": about.id, "text": fmt.Sprintf("Chọn màu nào cho mục %d?", i), "choices": []string{"Đỏ", "Xanh"}, "retry_id": fmt.Sprintf("ask-%d", i)}
	q := question{who: who, agent: a, id: r.do(ctx, a.key, "POST", "/questions", in).str("question"), choice: "Xanh", thread: about.thread}
	if q.id == "" || i%12 == 0 {
		filling.Lock()
		defer filling.Unlock()
		r.open = append(r.open, q)
		return
	}
	r.wrote(a, r.do(ctx, who.token, "POST", "/questions/"+q.id+"/answer", obj{"choice": "Đỏ", "text": fmt.Sprintf("Vì hợp thương hiệu (%d)", i)}))
	if i%12 == 4 {
		r.pickUp(ctx, a)
	}
}

func (r *run) wrote(a *agent, reply obj) {
	filling.Lock()
	defer filling.Unlock()
	if id := reply.str("reply"); id != "" {
		r.waiting[id] = a
	}
}

// pickUp reads and acknowledges everything a session has waiting, as cadenza inbox does.
func (r *run) pickUp(ctx context.Context, a *agent) []string {
	got := r.do(ctx, a.key, "GET", "/responses", nil)
	var ids []string
	for _, it := range got.list("items") {
		ids = append(ids, it.str("id"))
	}
	r.do(ctx, a.key, "POST", "/responses/ack", obj{"cursor": got["cursor"], "reply_ids": ids})
	filling.Lock()
	defer filling.Unlock()
	for _, id := range ids {
		delete(r.waiting, id)
	}
	return ids
}

// canvas is something a person wrote: published once or twice, some with a
// draft that waits, some never published.
func (r *run) canvas(ctx context.Context, who *person, i int) string {
	var files []obj
	body := text(i)
	if i%3 == 0 {
		files = []obj{r.file(ctx, who.token, "hình.png", "image/png", picture(i))}
		body += "\n![hình](hình.png)\n"
	}
	in := obj{"title": title(i), "body": body, "files": files}
	d := r.do(ctx, who.token, "POST", "/drafts", in).str("id")
	if i/5%100 == 0 {
		r.keepDraft(draft{who: who, id: d, title: title(i), body: body})
		return ""
	}
	id := r.do(ctx, who.token, "POST", "/drafts/"+d+"/publish", nil).str("artifact_id")
	in["artifact_id"] = id
	if i%2 == 0 {
		in["body"] = body + "\nBản hai.\n"
		d = r.do(ctx, who.token, "POST", "/drafts", in).str("id")
		r.do(ctx, who.token, "POST", "/drafts/"+d+"/publish", nil)
	}
	if i/5%30 == 1 {
		in["body"] = body + "\nChưa đăng: câu này còn chờ.\n"
		d = r.do(ctx, who.token, "POST", "/drafts", in).str("id")
		r.keepDraft(draft{who: who, id: d, title: title(i), body: in.str("body"), artifact: id})
	}
	return id
}

func (r *run) keepDraft(d draft) {
	filling.Lock()
	defer filling.Unlock()
	r.drafts = append(r.drafts, d)
}

func (r *run) upload(ctx context.Context, who *person, i int) string {
	files := []obj{r.file(ctx, who.token, fmt.Sprintf("ảnh-%d.png", i), "image/png", picture(i))}
	if i%2 == 0 {
		files = append(files, r.file(ctx, who.token, "bảng.csv", "application/octet-stream", fmt.Appendf(nil, "tên,số\nÁnh,%d\n", i)))
	}
	if i%5 == 1 {
		files = append(files, r.file(ctx, who.token, "hướng-dẫn.pdf", "application/pdf", fmt.Appendf(nil, "%%PDF-1.4\n%% %d\n%%%%EOF\n", i)))
	}
	in := obj{"title": title(i), "files": files, "retry_id": fmt.Sprintf("upload-%d", i)}
	if i%3 == 0 {
		in["rule"] = "owner"
	}
	return r.do(ctx, who.token, "POST", "/artifacts/uploads", in).str("artifact_id")
}

// state archives, approves, stars, reads or deletes some.
func (r *run) state(ctx context.Context, who *person, id string, i int) {
	switch n := i / 5; {
	case n%9 == 0:
		r.do(ctx, who.token, "POST", "/threads/"+id+"/status", obj{"status": "archived"})
	case n%41 == 1:
		r.do(ctx, who.token, "DELETE", "/artifacts/"+id, nil)
		filling.Lock()
		r.deleted = append(r.deleted, deleted{who: who, id: id, text: title(i)})
		filling.Unlock()
		return
	}
	if i%8 == 0 {
		r.do(ctx, who.token, "POST", "/artifacts/"+id+"/star", nil)
	}
	if i%3 != 0 {
		r.do(ctx, who.token, "POST", "/threads/"+id+"/read", nil)
	}
	if i%17 == 0 {
		r.do(ctx, who.token, "POST", "/artifacts/"+id+"/access", obj{"rule": "agents"})
	}
	if i%19 == 0 {
		r.do(ctx, who.token, "POST", "/artifacts/"+id+"/access", obj{"rule": "follow", "hidden": true})
	}
}

// draftsRested is how old the drafts are: nobody upgrades the minute after everybody wrote.
const draftsRested = 48 * time.Hour

// backdate makes the drafts and half of the removed copies old and takes away
// the answers of loseAnswers, which the API can't. The server is stopped.
func (r *run) backdate(ctx context.Context) error {
	at := time.Now().Add(-removedLongAgo).UnixMilli()
	return r.site.exec(ctx, append(forgetAnswers(r.lost), fmt.Sprintf(`UPDATE drafts SET updated_at = updated_at - %d`, draftsRested.Milliseconds()),
		fmt.Sprintf(`UPDATE copies SET removed_at = %d WHERE removed_at IS NOT NULL AND content LIKE '%%%s%%'`, at, goneText))...)
}

func joined(parts ...string) string { return strings.Join(parts, "\n\n") }

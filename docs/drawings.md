# Drawings

A **drawing** is an artifact you draw on: boxes, arrows, text, freehand lines and pictures. It is in the library like
a note, each save is a **version**, and search finds the words in it. The file behind it is an Excalidraw file
(`.excalidraw`), so a drawing can come from Excalidraw and go back to it.

## Make one

All of this is on the web.

- **+** → **New drawing** opens an empty board. **Save** makes version 1.
- **+** → **Upload files**, choose an `.excalidraw` file and tick **Add as a drawing you can edit**. Without the
  tick it stays a plain file.
- **Edit as drawing** under an agent's flowchart, or on an uploaded drawing file, makes a drawing of your own. The
  original stays as it is. For a flowchart the agent gets a comment with a link to your drawing.

## Look, comment and edit

- Web and phone open a drawing as a picture. Zoom in and leave a comment on a place in it.
- Web: **Edit** at the top of the page opens the board. **Download** in the ⋯ menu gives the `.excalidraw` file
  with its pictures.
- The phone shows drawings and takes comments. Editing is on the web.

## In a note

On the web, put the cursor in the note and choose **New drawing**. Draw on the board, then choose **Done**.
If you already have an `.excalidraw` file, choose **Picture** or drop it into the text. The drawing stays in sight
as you write, on the phone too. Readers see the picture even on a public page.

On the web, **Edit drawing** under the picture opens the board, and **Done** saves the note as a new version.
A drawing in a note can't hold pictures: make a separate drawing for those.

If the connection drops when you choose **Done**, the drawing is kept on this device. The note and the library say
so. Open the note and choose **Put it in** to add the drawing at the cursor.

While you write in the note on another device, or somebody else writes in it, a changed drawing can't be saved into
it. **Done** closes the board and keeps the drawing on this device. Beside the drawing the note says that it waits:
choose **Put it in** a few minutes after the writing stopped. The new words stay as they are.
If the drawing was taken out of the note meanwhile, the note says so: open it, and **Put it in** adds yours at the cursor.

## Two people

Share a drawing like any artifact. Somebody with **Can edit** saves versions under their name. Two people do not
draw on the same board at the same moment: when somebody saved before you, you choose to **look at** their version,
**use** it, or **keep yours** as the next version.

## Offline and unsaved changes

Changes that could not be saved stay on your device, and the bar reads **Offline · kept on this device**. Open the
drawing again to see when you made them, and save or discard them. A drawing that is open in another tab says so;
**Edit here instead** moves the editing to this tab.

## Copies, public pages and exports

A copy, a public page and an exported `.cadenza` file show the drawing as a picture, without scripts. An export
also holds the drawing file and its pictures.

## Limits

A drawing holds up to 5,000 shapes and 20 pictures, and its file up to 2 MB. A save or an upload that goes over one of
them says which, and how much the drawing has.

## What agents can do

An agent works with a drawing through the [CLI](reference/cli.md) or the [MCP tools](reference/mcp-tools.md).

**Post one.** One `.excalidraw` file becomes a drawing. Posting one again to the same artifact makes the next
version.

```sh
cadenza post plan.excalidraw --title "Harbour plan"
cadenza post plan.excalidraw --title "Harbour plan" --artifact t_123
```

**Read one.** `cadenza open` and the `open` tool list the shapes, one per line, with the id, the kind, the place, the
size and the text. A long list ends with how many shapes it leaves out. The CLI and `cadenza mcp` also put the file in
`.cadenza/artifacts/<id>/`.

```
drawing · version 2 · 4 shapes · 470×80
a1 rectangle 10,0 200×80
t1 text 20,20 120×25 "Harbour plan"
b1 ellipse 320,0 160×80
ar1 arrow a1 -> b1
```

**Change one.** `cadenza draw ID VERSION changes.json` adds, sets or removes shapes and saves the next version.
`VERSION` is the version from `open`. When the drawing changed since then, nothing is saved: open it again.
When no answer comes, the agent sends the same change on the same version again and gets the version it made.

```json
{
  "add": [
    { "id": "b1", "type": "ellipse", "x": 320, "y": 0, "width": 160, "height": 80, "text": "Quay" },
    { "id": "ar1", "type": "arrow", "from": "a1", "to": "b1" }
  ],
  "set": [{ "id": "a1", "x": 10 }],
  "remove": ["old1"]
}
```

- `add`: each shape needs its own `id` and a `type`. Left out, the place is 0,0 and the size 160×80. A line, arrow or
  freehand line without `points` runs from corner to corner of that size. `text` on a box, ellipse or diamond is its
  label.
- An arrow with `from` and `to` runs between the two shapes and stops just outside them. It follows them when `set`
  moves or resizes them.
- `set`: the `id` of a shape and what changes.
- Fields have the names Excalidraw gives them, such as `strokeColor` and `backgroundColor`. A misspelled one is refused
  and nothing is saved.
- `remove`: ids. The arrows of a removed shape let go of it.
- An empty `text` takes the label off. Changes that change nothing are refused with "nothing to change", without a
  version.

A shape the board could not open is refused by name, for example a line whose `points` are not a list of places. So is
a drawing that would be over 2 MB once your human saves it.

An agent can change a drawing it made in this session. For another one in your own library, it asks with
`cadenza open ID --edit` and you allow it.

A drawing somebody shared with you is not for your agents to change, even when you have **Can edit**: they read it
once you allow that, and with **Can edit** they comment with `cadenza comment`. You can change it on the web, or your
agent posts a drawing of its own.

A server before v0.3.13 refuses `draw` and keeps a posted `.excalidraw` file as a plain file.

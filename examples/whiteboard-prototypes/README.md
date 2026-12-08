# Interactive architecture example

This toy counter uses the existing registered prototype mechanism in two ways:
Saga-packaged HTML and repository-backed HTML pinned to a real local Git commit.
Both appear as native nodes on one Architecture whiteboard. Their full prototype
pages retain criterion annotations; the ordinary state node has exact code evidence.

From the repository root, build a local binary and create a new isolated fixture:

```sh
go build -o .devswarm-temp/change-saga ./cmd/change-saga
python3 examples/whiteboard-prototypes/create.py \
  --binary .devswarm-temp/change-saga --output .devswarm-temp/prototype-demo
```

Run the printed `serve` command, then open
<http://127.0.0.1:4321/technical/whiteboards/architecture>.
The generator refuses an existing output directory and changes only its new
fixture repository. No installed binary or application Saga is changed.

Both visible counters are already running when the board opens: use **Add event**
or **Reset** directly, without selecting, focusing or activating either node.
Pan and zoom keep each visible counter's state. The optional **Navigate canvas**
toggle lets you drag or scroll over the apps while they keep running; toggle it
off to use them again. Tab past an app reaches its Navigate canvas button.
Escape returns to canvas navigation from prototype controls or the canvas; keys inside
the sandbox belong to the app.

Offscreen nodes unload, and returning starts a fresh session automatically.
**Open prototype** opens the exact saved prototype on its existing full page,
including its story and criterion annotations.

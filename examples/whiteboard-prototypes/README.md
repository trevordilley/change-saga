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

Focus a counter using the canvas or Focus section menu. Choose **Activate
prototype**, then Add event or Reset. **Exit prototype** removes the frame and
returns keyboard focus to the board. Tab past the app's last control reaches
**Return to board**. Escape exits when a board control has focus; keys inside
the sandbox belong to the app. Pan, zoom, fit, focus changes and page navigation
end the interactive session. **Open prototype** opens the exact saved prototype
on its existing full page, including its story and criterion annotations.

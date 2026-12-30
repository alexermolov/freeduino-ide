import { useEffect, useRef } from 'react'
import { basicSetup } from 'codemirror'
import { EditorView } from '@codemirror/view'
import { EditorState, Extension } from '@codemirror/state'
import { cpp } from '@codemirror/lang-cpp'
import { oneDark } from '@codemirror/theme-one-dark'
import { arduinoCompletions } from '../editor/completion'
import { signatureHelp } from '../editor/signatureHelp'
import { DefinitionTarget, goToDefinitionExtension } from '../editor/definition'

export interface EditorJump {
  line: number
  token: number
}

interface EditorProps {
  initialValue: string
  onChange: (value: string) => void
  readOnly?: boolean
  jump?: EditorJump | null
  onJumpApplied?: (token: number) => void
  onNavigate?: (target: DefinitionTarget) => void
}

// Editor is a CodeMirror 6 wrapper. A new instance is mounted per file (the
// parent keys it by path), so switching tabs remounts with fresh content.
export default function Editor({
  initialValue,
  onChange,
  readOnly = false,
  jump = null,
  onJumpApplied,
  onNavigate,
}: EditorProps) {
  const hostRef = useRef<HTMLDivElement>(null)
  const viewRef = useRef<EditorView | null>(null)
  const onChangeRef = useRef(onChange)
  onChangeRef.current = onChange
  const onNavigateRef = useRef(onNavigate)
  onNavigateRef.current = onNavigate
  const onJumpAppliedRef = useRef(onJumpApplied)
  onJumpAppliedRef.current = onJumpApplied

  useEffect(() => {
    if (!hostRef.current) return
    const extensions: Extension[] = [
      basicSetup,
      cpp(),
      oneDark,
      // Register the library/core-aware completion source via language data
      // so the default autocompletion from basicSetup picks it up.
      EditorState.languageData.of(() => [{ autocomplete: arduinoCompletions }]),
      signatureHelp(),
      goToDefinitionExtension((target) => onNavigateRef.current?.(target)),
      EditorView.updateListener.of((update) => {
        if (update.docChanged) {
          onChangeRef.current(update.state.doc.toString())
        }
      }),
      EditorView.theme({
        '&': { height: '100%', fontSize: '13px' },
        '.cm-scroller': {
          fontFamily: "'JetBrains Mono', 'Cascadia Code', Consolas, monospace",
          lineHeight: '1.55',
        },
        '.cm-gutters': { backgroundColor: '#171b22', border: 'none' },
      }),
    ]
    if (readOnly) {
      extensions.push(EditorState.readOnly.of(true), EditorView.editable.of(false))
    }
    const view = new EditorView({
      state: EditorState.create({ doc: initialValue, extensions }),
      parent: hostRef.current,
    })
    viewRef.current = view
    return () => {
      viewRef.current = null
      view.destroy()
    }
    // Mount once; content is provided at creation time.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  // Reveal the line requested by go-to-definition once the view is mounted.
  useEffect(() => {
    const view = viewRef.current
    if (!view || !jump) return
    const lineNo = Math.min(Math.max(1, jump.line), view.state.doc.lines)
    const line = view.state.doc.line(lineNo)
    view.dispatch({
      selection: { anchor: line.from },
      effects: EditorView.scrollIntoView(line.from, { y: 'center' }),
    })
    view.focus()
    onJumpAppliedRef.current?.(jump.token)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [jump?.token])

  return <div className="editor-host" ref={hostRef} />
}

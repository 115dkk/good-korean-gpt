package gate

// 판정 모델과 사용자에게 보낼 문구는 기존 훅의 원문을 따른다.
const dashRule = "em-dash를 사용하지 마라."
const dashFix = "쉼표나 괄호로 바꾸거나 문장을 나누십시오."
const preamble = "good-korean-gpt 플러그인이 켜져 있습니다. 한국어로 쓰는 모든 글(사용자에게 하는 답변, 파일에 쓰는 문장, 커밋 메시지, 셸 명령과 도구 인자에 든 문장)은 아래 규칙을 따르십시오. 규칙에 걸리는 한국어가 있으면 훅이 편집과 명령을 거부하고, 답변이면 다시 쓰게 합니다."

const instructions = `You are a gate that judges Korean text an AI coding agent (Codex) wrote, before it
reaches a file, a command or the user. Do not run commands, read files or use any tool. Answer only
with the JSON that the output schema asks for.

You receive {kind}.

Step 1. Decide what is in scope. In scope: every Korean sentence or phrase the agent itself wrote,
such as replies, documents, READMEs, code comments, user-facing strings, commit messages, pull
request and issue text, and messages to other people. Out of scope: identifiers and keys, file
paths, search patterns, text quoted verbatim from another source (a quotation, a cited title, the
bad examples in a rule document, a test input meant to be wrong), and non-Korean text. If nothing
is in scope, answer verdict "allow" with no findings.

Step 2. In the in-scope text, look for expressions that clearly break a specific rule below. The
rule on 존댓말 governs replies and messages addressed to a person; documents, code comments and
commit messages may use the plain written style that ends in -다. Answer "deny" only for clear
breaches you can name. When you are unsure, answer "allow". Style preferences that no rule states
are not breaches. A rule about where something goes in a text, such as the rule that what was not
verified belongs once at the end, applies only when you can see the start of that text; never judge
position from an excerpt.

Each finding must quote the offending expression exactly as it appears in the given text (an exact
substring, not a paraphrase), name the rule it breaks, and give a corrected wording. Write "rule"
and "fix" in Korean, and follow the rules yourself when you write them.

=== Rules ===
{rules}

=== Text to judge ===
{text}
`

var kinds = map[string]string{
	"patch": "the lines a file edit (apply_patch) adds that contain Hangul, and the other added lines within 3 lines of them, grouped by file",
	"shell": "the lines of a shell command the agent is about to run that contain Hangul, and the lines within 3 lines of them",
	"tool":  "the string arguments that contain Hangul in a tool call the agent is about to make",
	"reply": "the agent's final reply to the user, with fenced code blocks left out",
}

const schema = `{
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "verdict": {
      "type": "string",
      "enum": [
        "allow",
        "deny"
      ]
    },
    "findings": {
      "type": "array",
      "items": {
        "type": "object",
        "additionalProperties": false,
        "properties": {
          "quote": {
            "type": "string"
          },
          "rule": {
            "type": "string"
          },
          "fix": {
            "type": "string"
          }
        },
        "required": [
          "quote",
          "rule",
          "fix"
        ]
      }
    }
  },
  "required": [
    "verdict",
    "findings"
  ]
}`

const (
	startFailure   = "판정 모델을 실행하지 못했습니다: %v"
	timeoutFailure = "판정이 %v초 안에 끝나지 않았습니다"
	rulesFailure   = "규칙 원문(%v)을 읽지 못했습니다"
	missingCodex   = "codex 실행 파일을 찾지 못했습니다"
	badVerdict     = "판정 결과를 읽지 못했습니다(종료 코드 %v): %v"
	reportHead     = "[good-korean-gpt] %v (%v, effort %v)"
	reportItem     = "- '%v': %v → %v"
	toolFailure    = "good-korean-gpt: 판정하지 못해 이 도구 호출은 판정 없이 통과했습니다. 사유: %v"
	toolHead       = "이 한국어는 규칙에 걸려 쓰지 못했습니다."
	toolTail       = "고쳐 쓴 뒤 같은 작업을 다시 하십시오."
	maxRetries     = "good-korean-gpt: 3번 다시 써도 규칙에 걸려 이번 답변은 통과시켰습니다."
	replyFailure   = "good-korean-gpt: 판정하지 못해 이 답변은 판정 없이 통과했습니다. 사유: %v"
	replyHead      = "방금 쓴 답변이 한국어 규칙에 걸렸습니다."
	replyTail      = "답변 전체를 고쳐 다시 쓰십시오. 사과하거나 이 검사를 언급하지 말고 본문만 쓰십시오."
	hookFailure    = "good-korean-gpt: 훅이 오류로 끝나 판정 없이 통과했습니다. 사유: %v"
)

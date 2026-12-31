// From the repository root, install the test dependencies in a temporary directory:
// deps=$(mktemp -d)
// npm install --prefix "$deps" --ignore-scripts @actions/expressions@0.3.62 yaml@2.9.1
// cp .github/tests/comment-approve.mjs "$deps/" && node "$deps/comment-approve.mjs"
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { Lexer, Parser, Evaluator, data } from "@actions/expressions";
import { parse } from "yaml";

const workflow = parse(readFileSync(".github/workflows/00-comment-approve.yaml", "utf8"));
const { tokens } = new Lexer(`!!(${workflow.jobs.approve.if})`).lex();
const condition = new Parser(tokens, ["github"], []).parse();

const github = {
  event_name: "issue_comment",
  event: {
    action: "created",
    issue: { state: "open", pull_request: { number: 42 } },
    comment: { body: "approve", user: { id: 96107941, login: "renamed-owner" } },
  },
};

function check(name, change, expected = false) {
  const input = structuredClone(github);
  change(input);
  const context = JSON.parse(JSON.stringify({ github: input }), data.reviver);
  const result = new Evaluator(condition, context).evaluate();
  assert.equal(result.coerceString(), String(expected), name);
}

check("same account after rename", () => {}, true);
check("old login taken by another account", g => {
  g.event.comment.user = { login: "y-writings", id: 123456 };
});
check("missing ID", g => { delete g.event.comment.user.id; });
check("wrong event", g => { g.event_name = "pull_request_target"; });
check("edited comment", g => { g.event.action = "edited"; });
check("ordinary issue", g => { delete g.event.issue.pull_request; });
check("closed PR", g => { g.event.issue.state = "closed"; });
check("wrong command", g => { g.event.comment.body = "approve later"; });

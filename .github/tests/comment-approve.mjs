// Requires Node.js 20+ and jq.
// From the repository root, install the test dependencies in a temporary directory:
// deps=$(mktemp -d)
// npm install --prefix "$deps" --ignore-scripts @actions/expressions@0.3.62 yaml@2.9.1
// cp .github/tests/comment-approve.mjs "$deps/" && node "$deps/comment-approve.mjs"
import { execFileSync } from "node:child_process";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { Lexer, Parser, Evaluator, data } from "@actions/expressions";
import { parse } from "yaml";

const workflow = parse(readFileSync(".github/workflows/00-comment-approve.yaml", "utf8"));
const { tokens } = new Lexer(`!!(${workflow.jobs.approve.if})`).lex();
const condition = new Parser(tokens, ["github"], []).parse();

const [guard, ...privileged] = workflow.jobs.approve.steps;
const filter = guard.run.match(/jq -r '([^']+)'/)[1];
for (const step of privileged) {
  assert.equal(step.if, "steps.check.outputs.matched == 'true'");
}

const github = {
  event_name: "issue_comment",
  event: {
    repository: { owner: { id: 96107941 } },
    action: "created",
    issue: { state: "open", pull_request: { number: 42 } },
    comment: { body: "approve", user: { type: "User", id: 96107941, login: "renamed-owner" } },
  },
};

function check(name, change, expected = false, jobEligible = expected) {
  const input = structuredClone(github);
  change(input);
  const context = JSON.parse(JSON.stringify({ github: input }), data.reviver);
  const result = new Evaluator(condition, context).evaluate();
  const matched = execFileSync("jq", ["-r", filter], {
    input: JSON.stringify(input.event),
    env: { GITHUB_EVENT_NAME: input.event_name, PATH: process.env.PATH },
    encoding: "utf8",
  }).trim();
  assert.equal(result.coerceString(), String(jobEligible), name);
  assert.equal(matched === "matched=true", expected, name);
}

check("same account after rename", () => {}, true);
check("old login taken by another account", g => {
  g.event.comment.user = { type: "User", login: "y-writings", id: 123456 };
});
check("missing ID", g => { delete g.event.comment.user.id; });
check("wrong event", g => { g.event_name = "pull_request_target"; });
check("edited comment", g => { g.event.action = "edited"; });
check("ordinary issue", g => { delete g.event.issue.pull_request; });
check("closed PR", g => { g.event.issue.state = "closed"; });
check("wrong command", g => { g.event.comment.body = "approve later"; });
check("string ID", g => { g.event.comment.user.id = "96107941"; }, false, true);
check("bot", g => { g.event.comment.user.type = "Bot"; });
check("transferred repository", g => { g.event.repository.owner.id = 123456; });
check("uppercase command", g => { g.event.comment.body = "APPROVE"; }, false, true);

const docs = workflow.jobs["approve-docs-and-config"];
const entire = parse(readFileSync(".github/workflows/00-entire-checkpoint-collection.yaml", "utf8"));
for (const job of [docs, entire.jobs["update-pr-body"]]) {
  const guard = new Parser(new Lexer(job.if).lex().tokens, ["github", "vars"], []).parse();
  for (const [full_name, vars, expected] of [
    ["owner/project", { PR_APPROVER_APP_ID: "123" }, true],
    ["fork/project", { PR_APPROVER_APP_ID: "123" }, false],
    [null, { PR_APPROVER_APP_ID: "123" }, false],
    ["owner/project", {}, job !== docs],
    ["owner/project", { PR_APPROVER_APP_ID: "" }, job !== docs],
  ]) {
    const github = {
      event_name: "pull_request",
      repository: "owner/project",
      event: { pull_request: { head: { repo: { full_name } } } },
    };
    const context = JSON.parse(JSON.stringify({ github, vars }), data.reviver);
    const result = new Evaluator(guard, context).evaluate();
    assert.equal(result.coerceString(), String(expected), job.name);
  }
}

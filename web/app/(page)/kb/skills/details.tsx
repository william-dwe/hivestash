import { approveSkill, rejectSkill, removeSkill } from "@/actions";
import type { SkillReview } from "@/lib";
import { day } from "./when";
import { AssetChoice, Choices, Decision, DecisionForm, Failed, Lock, Press, RemoveConfirm } from "./decide";
import { Cancel, ReviewPopup } from "./review";

const marks = { " ": "  ", "+": "+ ", "-": "- " };
const tone = { new: "good", changed: "warn", deleted: "bad", same: "", "will be deleted": "bad", "will be replaced": "warn" };

// Everything the owner sees before deciding. Every text is plain text: the panel API has already
// written out the characters that would not show.
export default function Details({ r, assets }: { r: SkillReview; assets: string[] }) {
  const update = r.kind === "update";
  // Only an update marks what differs; otherwise every line is simply the file.
  const title = update ? `Review the update to ${r.name}` : `Review ${r.name}`;
  const facts = [
    ["From", r.from], ["Source", r.source], ["Works with", r.works], ["Needs", r.needs], ["Suggested asset", r.asset],
    ["Replaces", r.replaces && `Approved ${day(r.replaces)}`], ["Files changed", update ? `${r.changed} of ${r.files.length}` : ""],
  ].filter(([, v]) => v);
  return (
    <Decision name={r.name} neverApproved={r.kind === "unapproved"}>
      <ReviewPopup label={title}>
        <div className="stack">
          <h3>{title}</h3>
          {facts.length > 0 && (
            <dl className="props">
              {facts.map(([k, v]) => <div key={k}><dt>{k}</dt><dd className="as-stored">{v}</dd></div>)}
            </dl>
          )}
          {r.note && <p className="alert warn">{r.note}</p>}
          {r.script && <p className="alert warn">This skill includes a script. Agents may run it on your machines.</p>}
          {r.files.map((f) => {
            // A committed file that will be lost is all lines that go, whatever the kind of review.
            const marked = update || f.status.startsWith("will be");
            return (
              <section key={`${f.path} ${f.status}`}>
                <h4>
                  <span className="as-stored">{f.path}</span>
                  {marked && f.status !== "same" && <span className={`badge ${tone[f.status]}`}>{f.status}</span>}
                </h4>
                {f.note ? <p className="muted">{f.note}</p> : (
                  <pre>
                    {f.lines.map((l, n) => (
                      <i key={n} className={marked ? { " ": undefined, "+": "add", "-": "del" }[l.op] : undefined}>
                        {marked && marks[l.op]}{l.text}
                        {update && l.noeol && f.status === "changed" && <small> (no new line at the end)</small>}
                      </i>
                    ))}
                    {f.lines.length === 0 && <i><small>empty file</small></i>}
                  </pre>
                )}
              </section>
            );
          })}
          <DecisionForm action={approveSkill} className="stack">
            {/* Enter on the Sensitive box presses the form's first button. This one comes first and can never be
                sent, as the empty required field fails it, so nothing happens. The real ones skip that check.
                A disabled button would not do: Chromium passes over it to the next. */}
            <button hidden />
            <input required hidden />
            <input type="hidden" name="id" value={r.id} />
            <input type="hidden" name="token" value={r.token} />
            <Lock>
              <AssetChoice assets={assets} />
              <label className="tick">
                <input type="checkbox" name="sensitive" defaultChecked={r.sensitive} />
                <span><strong>Sensitive</strong><small>Only keys that include sensitive notes can load it.</small></span>
              </label>
            </Lock>
            <Choices>
              <div className="buttons">
                {r.kind !== "unapproved" && <Press verb="reject" className="btn danger" formAction={rejectSkill} formNoValidate>Reject</Press>}
                <Cancel />
                <Press verb="approve" className="btn primary" formNoValidate>Approve</Press>
              </div>
            </Choices>
          </DecisionForm>
          {r.kind === "unapproved" && (
            <Choices>
              <DecisionForm action={removeSkill} className="next">
                <input type="hidden" name="name" value={r.name} />
                <RemoveConfirm title={`Remove ${r.name}?`} text="Its files are deleted from the knowledge base. Git keeps the history.">
                  Remove these files
                </RemoveConfirm>
              </DecisionForm>
            </Choices>
          )}
          <Failed />
        </div>
      </ReviewPopup>
    </Decision>
  );
}

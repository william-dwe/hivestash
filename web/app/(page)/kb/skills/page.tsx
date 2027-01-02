import Link from "next/link";
import { removeSkill } from "@/actions";
import Find from "@/app/component/knowledge/find";
import Frame from "@/app/component/layout/frame";
import { Feedback, Row } from "@/app/component/ui/feedback";
import Icon from "@/app/component/ui/icons";
import { api, type SkillList, type SkillReview } from "@/lib";
import { Decision, DecisionForm, RemoveConfirm } from "./decide";
import { errors, type Problem } from "./decision";
import Details from "./details";
import { Gone } from "./review";
import { ago, day } from "./when";

const kinds = { new: "New", update: "Update", unapproved: "Not approved" };

export default async function Skills({ searchParams }: { searchParams: Promise<{ q?: string; review?: string; error?: string }> }) {
  const { q = "", review, error } = await searchParams;
  const list = (await api<SkillList>(`/skills?${new URLSearchParams({ q })}`))!;
  const shown = review ? await api<SkillReview>(`/skill?id=${encodeURIComponent(review)}`) : null;
  // Only a form posted without JavaScript comes back with its problem in the address.
  const problem = error ? errors[error as Problem] ?? errors.failed : "";
  return (
    <Feedback>
    <Frame icon="skill" title="Skills">
      <Find key={q} path="/kb/skills" heading="Search your skills" q={q} />
      {problem && <p className="alert" role="alert">{problem}</p>}
      {review && !shown && <noscript><p className="alert">That is no longer waiting.</p></noscript>}
      {list.waiting.length > 0 && (
        <section className="card">
          <div className="card-head"><h2>Waiting for you <span className="count">{list.waiting.length}</span></h2></div>
          <table>
            <tbody>
              {list.waiting.map((w) => (
                <tr key={w.id}>
                  <td className="main">
                    <strong className="title">{w.name}</strong>
                    <div className="muted">
                      {w.description}{w.from && ` · from ${w.from}`}{w.proposed && `, ${ago(w.proposed)}`}
                    </div>
                  </td>
                  <td><span className="badge warn">{kinds[w.kind]}</span></td>
                  <td className="do">
                    <Link className="btn primary small" scroll={false} href={`/kb/skills?${new URLSearchParams({ review: w.id })}`}>Review</Link>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}
      <section className="card">
        <div className="card-head"><h2 id="skills" tabIndex={-1}>{q ? "Results" : "Skills"} <span className="count">{list.skills.length}</span></h2></div>
        {list.skills.length === 0 ? (
          <p className="empty">{q ? "Nothing matches." : "No approved skills yet. An agent can propose one, and it waits here for you."}</p>
        ) : (
          <table>
            <tbody>
              {list.skills.map((s) => (
                <Row key={s.name} name={s.name}>
                  <td className="main">
                    <Link className="title" href={`/document?id=skill-${s.name}`}>{s.name}</Link>
                    <div className="muted">{s.description}</div>
                  </td>
                  <td><span className="muted">{s.date && `Approved ${day(s.date)}`}</span></td>
                  <td><span className={s.sensitive ? "badge warn" : "badge"}>{s.sensitive ? "Sensitive" : "Normal"}</span></td>
                  <td className="do">
                    <Decision name={s.name}>
                      <DecisionForm action={removeSkill}>
                        <input type="hidden" name="name" value={s.name} />
                        <RemoveConfirm title={`Remove ${s.name}?`}
                          text="Agents can no longer load it, and its files are deleted from the knowledge base. Git keeps the history.">
                          <Icon name="trash" />Remove
                        </RemoveConfirm>
                      </DecisionForm>
                    </Decision>
                  </td>
                </Row>
              ))}
            </tbody>
          </table>
        )}
      </section>
      {shown && <Details key={shown.token} r={shown} />}
      {review && !shown && <Gone />}
    </Frame>
    </Feedback>
  );
}

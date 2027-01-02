import Link from "next/link";
import { removeSkill } from "@/actions";
import { Applied, ColumnButton, FilterProvider } from "@/app/component/knowledge/column-filters";
import { everyOption, filtered, href, read, type Key } from "@/app/component/knowledge/filters";
import Find from "@/app/component/knowledge/find";
import Frame from "@/app/component/layout/frame";
import { AssetBadge } from "@/app/component/ui/badges";
import { Feedback, Row } from "@/app/component/ui/feedback";
import Icon from "@/app/component/ui/icons";
import { api, listAssets, type SkillList, type SkillReview } from "@/lib";
import { Decision, DecisionForm, RemoveConfirm } from "./decide";
import { errors, type Problem } from "./decision";
import Details from "./details";
import { Gone } from "./review";
import { ago, day } from "./when";

const keys: Key[] = ["asset"];
const kinds = { new: "New", update: "Update", unapproved: "Not approved" };

export default async function Skills({ searchParams }: { searchParams: Promise<Partial<Record<string, string | string[]>>> }) {
  const query = await searchParams;
  const [q = "", review, error] = [query.q, query.review, query.error].map((v) => [v].flat()[0]);
  const list = (await api<SkillList>(`/skills?${new URLSearchParams({ q })}`))!;
  const shown = review ? await api<SkillReview>(`/skill?id=${encodeURIComponent(review)}`) : null;
  const selection = read(query, keys);
  const rows = list.skills.map((s) => ({ ...s, type: "skill", domain: "", verification: "" }));
  const skills = filtered(rows, selection);
  // Only a form posted without JavaScript comes back with its problem in the address.
  const problem = error ? errors[error as Problem] ?? errors.failed : "";
  return (
    <Feedback>
    <Frame icon="skill" title="Skills">
      <Find key={href("/kb/skills", q, selection)} path="/kb/skills" heading="Search your skills" q={q}>
        {selection.asset.map((a) => <input key={a} type="hidden" name="asset" value={a} />)}
      </Find>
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
      <FilterProvider state={{ path: "/kb/skills", q, total: rows.length, selection, options: everyOption(rows, selection, keys) }}>
      <section className="card">
        <div className="card-head">
          <h2 id="skills" tabIndex={-1}>{q ? "Results" : "Skills"} <span className="count">{skills.length}</span></h2>
          <Applied />
          {/* This table has no column headers. On a phone Applied has the button. */}
          {rows.length > 0 && <span className="not-phone"><ColumnButton column="asset" label="Asset" /></span>}
        </div>
        {list.skills.length === 0 ? (
          <p className="empty">{q ? "Nothing matches." : "No approved skills yet. An agent can propose one, and it waits here for you."}</p>
        ) : skills.length === 0 ? <p className="empty">Nothing matches these filters.</p> : (
          <table>
            <tbody>
              {skills.map((s) => (
                <Row key={s.name} name={s.name}>
                  <td className="main">
                    <Link className="title" href={`/document?id=skill-${s.name}`}>{s.name}</Link>
                    <div className="muted">{s.description}</div>
                  </td>
                  <td><span className="muted">{s.date && `Approved ${day(s.date)}`}</span></td>
                  <td><AssetBadge asset={s.asset} /></td>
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
      </FilterProvider>
      {shown && <Details key={shown.token} r={shown} assets={await listAssets()} />}
      {review && !shown && <Gone />}
    </Frame>
    </Feedback>
  );
}

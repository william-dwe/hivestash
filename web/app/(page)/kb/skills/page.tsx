import Link from "next/link";
import { removeSkill } from "@/actions";
import Find from "@/app/component/knowledge/find";
import Frame from "@/app/component/layout/frame";
import Confirm from "@/app/component/ui/confirm";
import Icon from "@/app/component/ui/icons";
import { api, type SkillList, type SkillReview } from "@/lib";
import Details from "./details";
import { ago, day } from "./when";

const errors: Record<string, string> = {
  changed: "It changed after you opened it, so nothing was done. Review it again.",
  notrecorded: "The files were committed, but the approval was not recorded, so agents cannot load this version. Review and approve it again.",
  notdeleted: "Agents can no longer load the skill, but its files could not be deleted. Remove it again.",
  kept: "Nothing was changed: the skill's folder holds changes that are not committed, which this would destroy. Commit or discard them, then approve again.",
  keptremove: "Agents can no longer load the skill. No file was deleted: its folder holds changes that are not committed. Commit or discard them, then remove it again from its review.",
  failed: "That could not be saved. Check the list below before trying again.",
};
const kinds = { new: "New", update: "Update", unapproved: "Not approved" };

export default async function Skills({ searchParams }: { searchParams: Promise<{ q?: string; review?: string; error?: string }> }) {
  const { q = "", review, error } = await searchParams;
  const list = (await api<SkillList>(`/skills?${new URLSearchParams({ q })}`))!;
  const shown = review ? await api<SkillReview>(`/skill?id=${encodeURIComponent(review)}`) : null;
  const problem = error ? errors[error] ?? errors.failed : review && !shown ? "That is no longer waiting." : "";
  return (
    <Frame icon="skill" title="Skills">
      <Find key={q} path="/kb/skills" heading="Search your skills" q={q} />
      {problem && <p className="alert" role="alert">{problem}</p>}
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
        <div className="card-head"><h2>{q ? "Results" : "Skills"} <span className="count">{list.skills.length}</span></h2></div>
        {list.skills.length === 0 ? (
          <p className="empty">{q ? "Nothing matches." : "No approved skills yet. An agent can propose one, and it waits here for you."}</p>
        ) : (
          <table>
            <tbody>
              {list.skills.map((s) => (
                <tr key={s.name}>
                  <td className="main">
                    <Link className="title" href={`/document?id=skill-${s.name}`}>{s.name}</Link>
                    <div className="muted">{s.description}</div>
                  </td>
                  <td><span className="muted">{s.date && `Approved ${day(s.date)}`}</span></td>
                  <td><span className={s.sensitive ? "badge warn" : "badge"}>{s.sensitive ? "Sensitive" : "Normal"}</span></td>
                  <td className="do">
                    <form action={removeSkill}>
                      <input type="hidden" name="name" value={s.name} />
                      <Confirm title={`Remove ${s.name}?`} action="Remove"
                        text="Agents can no longer load it, and its files are deleted from the knowledge base. Git keeps the history.">
                        <Icon name="trash" />Remove
                      </Confirm>
                    </form>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </section>
      {shown && <Details key={shown.token} r={shown} />}
    </Frame>
  );
}

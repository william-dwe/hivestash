import Frame from "@/app/component/layout/frame";
import { Feedback } from "@/app/component/ui/feedback";
import { api, listAssets, type Unassigned } from "@/lib";
import Unsorted from "./unsorted";

// What waits for a decision of the owner, one card for each kind.
export default async function Review() {
  const items = (await api<Unassigned[]>("/unassigned")) ?? [];
  return (
    <Feedback>
      <Frame icon="review" title="Review" about="What waits for you">
        <Unsorted items={items} assets={await listAssets()} />
      </Frame>
    </Feedback>
  );
}

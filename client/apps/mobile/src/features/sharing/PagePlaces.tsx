/** Where a page that isn't made yet will live. None is checked when the chosen server is gone. */
import { placeKey, type PublishPlace } from "@cadenza/app-state";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { FormPart } from "./PageForm";

export function PagePlaces(props: { places: PublishPlace[]; place: PublishPlace | undefined; onPlace: (p: PublishPlace) => void }) {
  return (
    <FormPart label="Where it lives">
      <CellGroup testID="page-places">
        {props.places.map((p) => (
          <Cell
            key={placeKey(p)}
            role="radio"
            title={p.name}
            sub={p.address}
            checked={p === props.place}
            onPress={() => props.onPlace(p)}
          />
        ))}
      </CellGroup>
    </FormPart>
  );
}

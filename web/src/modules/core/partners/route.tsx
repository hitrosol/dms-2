import { useNavigate } from "react-router-dom";
import { PartnerList } from "./List";
import { PartnerDetail } from "./Detail";
import { PartnerForm } from "./Form";
import { createPartner } from "../../../api/partners";

export function PartnerNew() {
  const navigate = useNavigate();
  return (
    <PartnerForm
      onSubmit={async (d) => {
        const p = await createPartner(d);
        navigate(`/admin/partner/${p.id}`);
      }}
    />
  );
}

export { PartnerList, PartnerDetail };

// Local mode: where phones can find this server and which address the QR code opens.
import { useEffect, useState } from "react";
import { askVersion } from "@cadenza/app-state";
import type { Version } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";

const KIND_LABEL: Record<string, string> = {
  lan: "On this network",
  mdns: "On this network by name",
  vpn: "On your VPN",
  public: "Public address",
};

export function ServerAddresses() {
  const { client } = useServices();
  const [server, setServer] = useState<Version>();
  const [pick, setPick] = useState(0);
  useEffect(() => {
    let live = true;
    askVersion(client).then(
      (v) => live && setServer(v),
      () => live && setServer(undefined),
    );
    return () => {
      live = false;
    };
  }, [client]);
  const discovery = server?.discovery;
  const addrs = server?.addresses?.filter((a) => a.kind !== "this_computer") ?? [];
  const chosen = addrs[pick] ?? addrs[0];
  const status = discovery && (
    <p className="set-hint">
      <strong>LAN discovery is {discovery.on ? "on" : "off"}.</strong>{" "}
      {discovery.on ? "Phones on the same Wi-Fi can find this server." : discovery.reason}
    </p>
  );
  if (!chosen) return status ?? null;
  const qr = `${client.baseUrl}/api/v1/server/qr.svg?url=${encodeURIComponent(chosen.url)}`;
  return (
    <div className="set-addresses">
      <img className="set-qr" src={qr} alt={`QR code that adds ${chosen.url} in the Cadenza app`} width={160} height={160} />
      <div className="set-addr-list">
        {status}
        <ul className="set-cells">
          {addrs.map((a, i) => (
            <li key={a.url} className="set-cell">
              <button
                type="button"
                className={`set-addr${a === chosen ? " on" : ""}`}
                aria-pressed={a === chosen}
                onClick={() => setPick(i)}
              >
                <span className="mono">{a.url}</span>
                <span className="set-sub">{KIND_LABEL[a.kind] ?? a.kind}</span>
              </button>
            </li>
          ))}
        </ul>
        <p className="set-hint">Choose an address, then scan the QR code or type the address under Add a source on your phone.</p>
      </div>
    </div>
  );
}

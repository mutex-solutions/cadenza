import { useEffect, useState } from "react";
import type { ServerAddress } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";

const KIND_LABEL: Record<string, string> = {
  lan: "On this network",
  vpn: "On your VPN",
  public: "Public address",
  this_computer: "On the server's computer",
};

/**
 * Where a phone reaches this server, with a QR code the phone's camera opens
 * in the Cadenza app (round 1 #19). Local mode only: the server lists its
 * addresses in /api/v1/version and draws the code itself.
 */
export function ServerAddresses() {
  const { client } = useServices();
  const [addrs, setAddrs] = useState<ServerAddress[] | null>(null);
  const [pick, setPick] = useState(0);
  useEffect(() => {
    let live = true;
    client.call("version").then(
      (v) => live && setAddrs((v.addresses ?? []).filter((a) => a.kind !== "this_computer")),
      () => live && setAddrs([]),
    );
    return () => {
      live = false;
    };
  }, [client]);
  if (!addrs || addrs.length === 0) return null;
  const chosen = addrs[Math.min(pick, addrs.length - 1)]!;
  const qr = `${client.baseUrl}/api/v1/server/qr.svg?url=${encodeURIComponent(chosen.url)}`;
  return (
    <div className="set-addresses">
      <img className="set-qr" src={qr} alt={`QR code that adds ${chosen.url} in the Cadenza app`} width={160} height={160} />
      <div className="set-addr-list">
        <p className="set-hint">Scan with the phone's camera to open the Cadenza app with this address, or type it under Add a source:</p>
        <ul className="set-cells">
          {addrs.map((a, i) => (
            <li key={a.url} className="set-cell">
              <button type="button" className={`set-addr${i === pick ? " on" : ""}`} aria-pressed={i === pick} onClick={() => setPick(i)}>
                <span className="mono">{a.url}</span>
                <span className="set-sub">{KIND_LABEL[a.kind] ?? a.kind}</span>
              </button>
            </li>
          ))}
        </ul>
        <p className="set-hint">The phone must be on the same Wi-Fi, or on your VPN for a VPN address.</p>
      </div>
    </div>
  );
}

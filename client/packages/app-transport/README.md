# @cadenza/app-transport

The part of the Cadenza apps that talks to a server: a typed client over the
endpoint table generated from the server's spec, file uploads, and a sync
engine that follows the server's change log (live, or by polling) and keeps an
offline copy.

```ts
import { createClient } from "@cadenza/app-transport";

const client = createClient({ baseUrl: "https://cadenza.example.com" });
await client.call("login", { body: { password } }); // name, params and body are typed from the spec
```

`src/api.gen.ts` and `src/api.later.gen.ts` are generated; regenerate them with `make gen`
from the repository root.

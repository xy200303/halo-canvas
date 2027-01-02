import type { Express } from "express";
import dns from "node:dns";
import { lookup as dnsLookup } from "node:dns/promises";
import http from "node:http";
import https from "node:https";
import net from "node:net";
import type { Readable } from "node:stream";
import { pipeline } from "node:stream/promises";
import axios from "axios";

const requestHeaders = new Set(["accept", "accept-language", "authorization", "content-type", "depth", "range", "if-none-match", "if-modified-since", "if-match", "if-unmodified-since", "x-amz-date", "x-amz-content-sha256", "x-amz-security-token"]);
const responseHeaders = ["content-type", "content-range", "accept-ranges", "etag", "last-modified"];
const failure = { error: { code: "NETWORK_REQUEST_FAILED", message: "请求未完成，请检查目标地址、登录信息或网络连接后重试。" } };

function isBlockedIpv4Octets(a: number, b: number, c: number): boolean {
    if (a === 0) return true; // 0.0.0.0/8 ("this" host/network)
    if (a === 10) return true; // 10.0.0.0/8 RFC1918
    if (a === 100 && b >= 64 && b <= 127) return true; // 100.64.0.0/10 CGNAT
    if (a === 127) return true; // 127.0.0.0/8 Loopback
    if (a === 169 && b === 254) return true; // 169.254.0.0/16 Link-local & Cloud IMDS
    if (a === 172 && b >= 16 && b <= 31) return true; // 172.16.0.0/12 RFC1918
    if (a === 192 && b === 0 && c === 0) return true; // 192.0.0.0/24 IETF protocol assignments
    if (a === 192 && b === 168) return true; // 192.168.0.0/16 RFC1918
    if (a === 198 && (b === 18 || b === 19)) return true; // 198.18.0.0/15 Benchmarking
    if (a >= 224) return true; // Multicast & Reserved
    return false;
}

function parseIpv4Octets(ip: string): [number, number, number, number] | null {
    const parts = ip.split(".");
    if (parts.length !== 4) return null;
    const nums = parts.map((p) => (/^\d{1,3}$/.test(p) ? Number(p) : Number.NaN));
    if (nums.some((n) => !Number.isInteger(n) || n < 0 || n > 255)) return null;
    return [nums[0], nums[1], nums[2], nums[3]];
}

function parseIpv6Bytes(rawIp: string): Uint8Array | null {
    if (rawIp.includes("%")) return null; // Reject IPv6 zone-scoped link-local literals
    let ip = rawIp.toLowerCase();
    const lastColon = ip.lastIndexOf(":");
    if (lastColon !== -1 && ip.slice(lastColon + 1).includes(".")) {
        const v4 = parseIpv4Octets(ip.slice(lastColon + 1));
        if (!v4) return null;
        const hi = ((v4[0] << 8) | v4[1]).toString(16);
        const lo = ((v4[2] << 8) | v4[3]).toString(16);
        ip = `${ip.slice(0, lastColon)}:${hi}:${lo}`;
    }
    const halves = ip.split("::");
    if (halves.length > 2) return null;
    const left = halves[0] ? halves[0].split(":") : [];
    const right = halves.length === 2 && halves[1] ? halves[1].split(":") : [];
    const missing = 8 - (left.length + right.length);
    if ((halves.length === 1 && missing !== 0) || (halves.length === 2 && missing < 1)) return null;
    const groups = [...left, ...Array<string>(halves.length === 2 ? missing : 0).fill("0"), ...right];
    if (groups.length !== 8) return null;
    const out = new Uint8Array(16);
    for (let i = 0; i < 8; i++) {
        if (!/^[0-9a-f]{1,4}$/.test(groups[i])) return null;
        const val = Number.parseInt(groups[i], 16);
        out[i * 2] = (val >> 8) & 0xff;
        out[i * 2 + 1] = val & 0xff;
    }
    return out;
}

export function isBlockedNetworkIp(ip: string): boolean {
    const clean = ip.trim().replace(/^\[|\]$/g, "");
    const family = net.isIP(clean);
    if (family === 4) {
        const octets = parseIpv4Octets(clean);
        return !octets || isBlockedIpv4Octets(octets[0], octets[1], octets[2]);
    }
    if (family === 6) {
        const bytes = parseIpv6Bytes(clean);
        if (!bytes) return true;
        const allZeroPrefix10 = bytes.slice(0, 10).every((b) => b === 0);
        const allZeroPrefix12 = allZeroPrefix10 && bytes[10] === 0 && bytes[11] === 0;
        // ::/128 unspecified or ::1/128 loopback
        if (allZeroPrefix12 && bytes[12] === 0 && bytes[13] === 0 && bytes[14] === 0 && (bytes[15] === 0 || bytes[15] === 1)) {
            return true;
        }
        // IPv4-mapped ::ffff:0:0/96 or IPv4-compatible ::/96
        const isV4Mapped = allZeroPrefix10 && bytes[10] === 0xff && bytes[11] === 0xff;
        if (isV4Mapped || allZeroPrefix12) {
            return isBlockedIpv4Octets(bytes[12], bytes[13], bytes[14]);
        }
        // NAT64 64:ff9b::/96
        if (
            bytes[0] === 0x00 &&
            bytes[1] === 0x64 &&
            bytes[2] === 0xff &&
            bytes[3] === 0x9b &&
            bytes.slice(4, 12).every((b) => b === 0)
        ) {
            return isBlockedIpv4Octets(bytes[12], bytes[13], bytes[14]);
        }
        if ((bytes[0] & 0xfe) === 0xfc) return true; // fc00::/7 Unique Local (ULA)
        if (bytes[0] === 0xfe && (bytes[1] & 0xc0) === 0x80) return true; // fe80::/10 Link-local
        if (bytes[0] === 0xfe && (bytes[1] & 0xc0) === 0xc0) return true; // fec0::/10 Site-local
        if (bytes[0] === 0xff) return true; // ff00::/8 Multicast
        return false;
    }
    return true;
}

export async function assertSafePublicTargetUrl(target: URL, reqHostHeader?: string): Promise<void> {
    if (!["http:", "https:"].includes(target.protocol) || target.username || target.password) {
        throw new Error("UNSAFE_URL");
    }
    if (reqHostHeader && target.origin === `http://${reqHostHeader}`) {
        throw new Error("UNSAFE_URL");
    }
    const hostname = target.hostname.trim().replace(/^\[|\]$/g, "").toLowerCase();
    if (
        !hostname ||
        hostname === "localhost" ||
        hostname.endsWith(".localhost") ||
        hostname.endsWith(".local") ||
        hostname === "metadata.google.internal"
    ) {
        throw new Error("SSRF_BLOCKED");
    }
    if (net.isIP(hostname)) {
        if (isBlockedNetworkIp(hostname)) throw new Error("SSRF_BLOCKED");
        return;
    }
    const records = await dnsLookup(hostname, { all: true, verbatim: true });
    if (!records.length || records.some((rec) => isBlockedNetworkIp(rec.address))) {
        throw new Error("SSRF_BLOCKED");
    }
}

const ssrfSafeLookup: typeof dns.lookup = ((
    hostname: string,
    options: unknown,
    callback?: (err: NodeJS.ErrnoException | null, address: string | dns.LookupAddress[], family?: number) => void,
) => {
    const cb = typeof options === "function" ? (options as typeof callback) : callback;
    const opts = typeof options === "object" && options !== null ? (options as dns.LookupOptions) : {};
    dns.lookup(hostname, { ...opts, all: true }, (err, addresses) => {
        if (err) return cb?.(err, "", 4);
        const list = Array.isArray(addresses) ? addresses : [];
        if (!list.length || list.some((item) => isBlockedNetworkIp(item.address))) {
            const blockedErr = Object.assign(new Error("SSRF target IP blocked"), { code: "ESSRFBLOCKED" });
            return cb?.(blockedErr, "", 4);
        }
        if (opts.all) {
            return cb?.(null, list);
        }
        return cb?.(null, list[0].address, list[0].family);
    });
}) as typeof dns.lookup;

const safeHttpAgent = new http.Agent({ lookup: ssrfSafeLookup });
const safeHttpsAgent = new https.Agent({ lookup: ssrfSafeLookup });

export function mountNetwork(app: Express) {
    app.all(["/api/network", "/api/network/sync"], async (req, res) => {
        const scoped = /^\/api\/network\/sync\/?$/i.test(req.path);
        if (scoped) res.setHeader("x-canvas-sync-proxy", "1");
        if (typeof req.query.url !== "string" || !URL.canParse(req.query.url)) return void res.status(400).json(failure);
        let currentTarget = new URL(req.query.url);
        try {
            await assertSafePublicTargetUrl(currentTarget, req.headers.host);
        } catch (err) {
            const status = err instanceof Error && err.message === "SSRF_BLOCKED" ? 403 : 400;
            return void res.status(status).json(failure);
        }

        const controller = new AbortController();
        req.on("aborted", () => controller.abort());
        res.on("close", () => { if (!res.writableEnded) controller.abort(); });
        const headers: Record<string, string> = {};
        for (const [name, value] of Object.entries(req.headers)) {
            if ((requestHeaders.has(name) || scoped && name === "cache-control") && typeof value === "string") headers[name] = value;
        }
        const hasBodyStream = Boolean(req.headers["content-length"] || req.headers["transfer-encoding"]);
        const canFollowRedirects = !scoped && !hasBodyStream && (req.method === "GET" || req.method === "HEAD");

        try {
            let upstream = await axios.request<Readable>({
                url: currentTarget.href,
                method: req.method,
                headers,
                maxRedirects: 0,
                httpAgent: safeHttpAgent,
                httpsAgent: safeHttpsAgent,
                data: hasBodyStream ? req : undefined,
                responseType: "stream",
                validateStatus: () => true,
                signal: controller.signal,
            });

            let hops = 0;
            while (
                canFollowRedirects &&
                hops < 3 &&
                [301, 302, 303, 307, 308].includes(upstream.status) &&
                typeof upstream.headers.location === "string"
            ) {
                upstream.data.destroy();
                const nextUrl = new URL(upstream.headers.location, currentTarget);
                try {
                    await assertSafePublicTargetUrl(nextUrl, req.headers.host);
                } catch {
                    return void res.status(403).json(failure);
                }
                currentTarget = nextUrl;
                hops += 1;
                upstream = await axios.request<Readable>({
                    url: currentTarget.href,
                    method: upstream.status === 303 ? "GET" : req.method,
                    headers,
                    maxRedirects: 0,
                    httpAgent: safeHttpAgent,
                    httpsAgent: safeHttpsAgent,
                    responseType: "stream",
                    validateStatus: () => true,
                    signal: controller.signal,
                });
            }

            if ([301, 302, 303, 307, 308].includes(upstream.status) && !scoped) {
                upstream.data.destroy();
                return void res.status(403).json(failure);
            }

            res.status(upstream.status);
            res.setHeader("Content-Security-Policy", "sandbox; default-src 'none'");
            if (upstream.status >= 400) {
                upstream.data.destroy();
                return void res.json(failure);
            }
            for (const name of responseHeaders) {
                const value = upstream.headers[name];
                if (typeof value === "string") res.setHeader(name, value);
            }
            await pipeline(upstream.data, res, { signal: controller.signal });
        } catch (err) {
            if (controller.signal.aborted) return;
            const isSsrf =
                err instanceof Error &&
                ((err as NodeJS.ErrnoException).code === "ESSRFBLOCKED" || err.message.includes("SSRF"));
            if (res.headersSent) res.destroy();
            else res.status(isSsrf ? 403 : 502).json(failure);
        }
    });
}

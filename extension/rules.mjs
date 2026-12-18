const TYPES = Object.freeze({socks5: 'SOCKS5', https: 'HTTPS'});
const DNS_LABEL = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;

function normalizeDns(raw) {
  const host = String(raw ?? '').trim().toLowerCase().replace(/\.$/, '');
  if (!host || host.length > 253 || !host.split('.').every(label => DNS_LABEL.test(label))) {
    throw new Error('호스트는 영문 도메인 또는 IPv4 주소만 입력하세요. URL, 와일드카드, 공백은 사용할 수 없어요.');
  }
  return host;
}

export function validate(input) {
  const type = String(input.type ?? '');
  if (!Object.hasOwn(TYPES, type)) throw new Error('지원하는 프록시 유형을 선택하세요.');
  const host = normalizeDns(input.host);
  if (/^[0-9.]+$/.test(host)) {
    const octets = host.split('.');
    if (octets.length !== 4 || !octets.every(x => /^(0|[1-9]\d{0,2})$/.test(x) && Number(x) <= 255)) {
      throw new Error('올바른 IPv4 주소를 입력하세요.');
    }
  }
  const port = String(input.port ?? '').trim();
  if (!/^[1-9]\d{0,4}$/.test(port) || Number(port) > 65535) {
    throw new Error('포트는 1~65535 사이 정수여야 해요.');
  }
  const raw = String(input.domains ?? '');
  if (raw.length > 25500) throw new Error('사이트 목록이 너무 길어요.');
  const domains = [...new Set(raw.split(/\r?\n/).filter(x => x.trim()).map(normalizeDns))];
  if (!domains.length || domains.length > 100 || domains.some(x => !x.includes('.') || /^[0-9.]+$/.test(x))) {
    throw new Error('사이트는 영문 도메인으로 1~100개 입력하세요.');
  }
  return {type, host, port, domains};
}

export function makePac(input) {
  const {type, host, port, domains} = validate(input);
  const destination = JSON.stringify(TYPES[type] + ' ' + host + ':' + port);
  return `function FindProxyForURL(url, host) {
  if (!/^https?:/i.test(url)) return "DIRECT";
  host = host.toLowerCase().replace(/\\.$/, "");
  var domains = ${JSON.stringify(domains)};
  for (var i = 0; i < domains.length; i++) {
    var d = domains[i];
    if (host === d || host.slice(-(d.length + 1)) === "." + d) return ${destination};
  }
  return "DIRECT";
}`;
}

/**
 * The few MQTT 3.1.1 packets a test call needs, so it can talk to a broker over a WebSocket from the browser: connect,
 * subscribe, publish (QoS 0), disconnect, and reading what comes back. Nothing here needs a library.
 */

const encoder = new TextEncoder();
const decoder = new TextDecoder();

/** MQTT writes a length in 1 to 4 bytes, seven bits at a time, with the top bit saying more follows. */
function remainingLength(length: number): number[] {
  const bytes: number[] = [];
  let rest = length;
  do {
    let digit = rest % 128;
    rest = Math.floor(rest / 128);
    if (rest > 0) digit |= 0x80;
    bytes.push(digit);
  } while (rest > 0);
  return bytes;
}

/** A string is its length in two bytes, then its UTF-8. */
function text(value: string): number[] {
  const bytes = [...encoder.encode(value)];
  return [bytes.length >> 8, bytes.length & 0xff, ...bytes];
}

function packet(first: number, body: number[]): Uint8Array {
  return Uint8Array.from([first, ...remainingLength(body.length), ...body]);
}

export function encodeConnect(clientId: string, keepAliveSeconds = 30, credentials?: { username: string; password: string }): Uint8Array {
  // Protocol "MQTT", level 4 (3.1.1), a clean session, and the user name and password when there are any.
  const flags = 0x02 | (credentials ? 0xc0 : 0);
  return packet(0x10, [...text("MQTT"), 4, flags, keepAliveSeconds >> 8, keepAliveSeconds & 0xff, ...text(clientId), ...(credentials ? [...text(credentials.username), ...text(credentials.password)] : [])]);
}

export function encodeSubscribe(packetId: number, topic: string): Uint8Array {
  return packet(0x82, [packetId >> 8, packetId & 0xff, ...text(topic), 0]);
}

export function encodePublish(topic: string, payload: string): Uint8Array {
  return packet(0x30, [...text(topic), ...encoder.encode(payload)]);
}

export function encodeDisconnect(): Uint8Array {
  return Uint8Array.from([0xe0, 0x00]);
}

interface MqttPacket {
  /** 2 is CONNACK, 3 PUBLISH, 9 SUBACK. */
  type: number;
  flags: number;
  body: Uint8Array;
}

/** The packets in what a WebSocket frame carried. A frame that stops short of its last packet drops that one. */
export function decodePackets(bytes: Uint8Array): MqttPacket[] {
  const packets: MqttPacket[] = [];
  let at = 0;
  while (at < bytes.length) {
    const first = bytes[at++];
    let length = 0;
    let multiplier = 1;
    let digit: number;
    do {
      if (at >= bytes.length) return packets;
      digit = bytes[at++];
      length += (digit & 0x7f) * multiplier;
      multiplier *= 128;
    } while (digit & 0x80);
    if (at + length > bytes.length) return packets;
    packets.push({ type: first >> 4, flags: first & 0x0f, body: bytes.slice(at, at + length) });
    at += length;
  }
  return packets;
}

export function decodePublish(received: MqttPacket): { topic: string; payload: string } {
  const topicLength = (received.body[0] << 8) | received.body[1];
  const topic = decoder.decode(received.body.slice(2, 2 + topicLength));
  // A message with a QoS above 0 has a packet id before the payload.
  const qos = (received.flags >> 1) & 0x03;
  const start = 2 + topicLength + (qos > 0 ? 2 : 0);
  return { topic, payload: decoder.decode(received.body.slice(start)) };
}

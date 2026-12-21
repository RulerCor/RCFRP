// SPDX-License-Identifier: LicenseRef-MITNC-1.0
// Independent wire check. No game installation, Microsoft account, external
// service, or actual game world is involved. See TestOrganizationJavaInterop.
'use strict'
const assert = require('node:assert/strict')
const net = require('node:net')
const { once } = require('node:events')
const { randomUUID } = require('node:crypto')
const mc = require('minecraft-protocol')
const data = require('minecraft-data')
const protocol = v => data(v).version.minecraftVersion
const sockets = new Set()
const received = new Set()
const redirected = new Set()
let port
const first = 'rcfrp.127-0-0-1.sslip.io'

function wire (socket, isServer) {
  sockets.add(socket)
  socket.setTimeout(30000, () => socket.destroy(new Error('socket timed out')))
  const chunks = socket.iterator({ destroyOnReturn: false })
  let cache = Buffer.alloc(0)
  async function take (size) {
    while (cache.length < size) {
      const chunk = await chunks.next()
      assert.ok(!chunk.done, 'early EOF')
      cache = Buffer.concat([cache, chunk.value])
    }
    const out = cache.subarray(0, size)
    cache = cache.subarray(size)
    return out
  }
  return {
    send (v, state, name, params) {
      const codec = mc.createSerializer({ version: protocol(v), state, isServer })
      const bytes = codec.createPacketBuffer({ name, params })
      const prefix = []
      for (let n = bytes.length; ; n >>>= 7) {
        prefix.push((n & 127) | (n > 127 ? 128 : 0))
        if (n < 128) break
      }
      socket.write(Buffer.concat([Buffer.from(prefix), bytes]))
    },
    async read (v, state) {
      let n = 0
      for (let shift = 0; ; shift += 7) {
        assert.ok(shift < 21)
        const value = (await take(1))[0]
        n |= (value & 127) << shift
        if (value < 128) break
      }
      const bytes = await take(n)
      const codec = mc.createDeserializer({ version: protocol(v), state, isServer })
      const result = codec.parsePacketBuffer(bytes)
      assert.equal(result.metadata.size, n)
      return result.data
    }
  }
}

async function serve (connection) {
  const w = wire(connection, true)
  const hello = await w.read(766, 'handshaking')
  assert.equal(hello.name, 'set_protocol')
  const { protocolVersion: v, nextState, serverHost, serverPort } = hello.params
  assert.ok(nextState === 2 || nextState === 3)
  assert.equal(serverHost, nextState === 3 ? '127.0.0.2' : first)
  assert.equal(serverPort, port)
  const request = await w.read(v, 'login')
  assert.equal(request.name, 'login_start')
  const { username, playerUUID } = request.params
  if (nextState === 3) redirected.add(v)
  w.send(v, 'login', 'success', { uuid: playerUUID, username, properties: [], strictErrorHandling: false })
  assert.equal((await w.read(v, 'login')).name, 'login_acknowledged')
  w.send(v, 'configuration', 'keep_alive', { keepAliveId: BigInt(v) })
  const reply = await w.read(v, 'configuration')
  assert.equal(reply.name, 'keep_alive')
  assert.equal(String(reply.params.keepAliveId), String(v))
  assert.ok(!received.has(playerUUID))
  received.add(playerUUID)
  w.send(v, 'configuration', 'keep_alive', { keepAliveId: 9999n })
}

async function player (id, v) {
  const username = 'wire' + id
  const playerUUID = randomUUID()
  for (let hop = 0; hop < 2; hop++) {
    const serverHost = hop ? '127.0.0.2' : first
    // Only DNS is substituted here. Loopback never requires a public resolver.
    const socket = net.createConnection(port, hop ? serverHost : '127.0.0.1')
    const w = wire(socket, false)
    await once(socket, 'connect')
    w.send(v, 'handshaking', 'set_protocol', { protocolVersion: v, serverHost, serverPort: port, nextState: hop + 2 })
    w.send(v, 'login', 'login_start', { username, playerUUID })
    const login = await w.read(v, 'login')
    assert.equal(login.name, 'success')
    assert.equal(login.params.username, username)
    assert.equal(login.params.uuid, playerUUID)
    w.send(v, 'login', 'login_acknowledged', {})
    const reply = await w.read(v, 'configuration')
    if (reply.name === 'transfer') {
      assert.equal(hop, 0)
      assert.equal(reply.params.host, '127.0.0.2')
      assert.equal(reply.params.port, port)
      socket.destroy()
      continue
    }
    assert.equal(reply.name, 'keep_alive')
    assert.equal(String(reply.params.keepAliveId), String(v))
    w.send(v, 'configuration', 'keep_alive', { keepAliveId: BigInt(v) })
    assert.equal(String((await w.read(v, 'configuration')).params.keepAliveId), '9999')
    return hop
  }
  throw new Error('more than one redirect')
}

function fatal (err) {
  console.error(err)
  process.exit(1)
}
async function exercise () {
  const server = net.createServer(c => serve(c).catch(fatal))
  server.listen(0, '127.0.0.1')
  await once(server, 'listening')
  console.log(server.address().port)
  const [line] = await once(process.stdin, 'data')
  port = Number(line.toString().trim())
  process.stdin.pause()
  assert.ok(port >= 1024 && port <= 65535)
  // Pair logins for each revision to force both paths for every packet schema.
  const counts = [0, 0]
  for (let v = 766; v <= 775; v++) {
    const replies = await Promise.all([player(2 * v, v), player(2 * v + 1, v)])
    for (const hop of replies) counts[hop]++
  }
  for (const hop of await Promise.all(Array.from({ length: 10 }, (_, i) => player(i, 766 + i)))) counts[hop]++
  assert.deepEqual(counts, [15, 15])
  assert.equal(received.size, 30)
  assert.equal(redirected.size, 10)
  console.log('PrismarineJS: 30 players, 15 per path, native transfer + keepalive validated on every protocol 766 through 775')
  for (const s of sockets) s.destroy()
  server.close()
}
exercise().catch(fatal)

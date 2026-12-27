// Cliente da API. Os caminhos são relativos: em desenvolvimento o Vite faz
// proxy de /api para o backend; em produção o nginx faz o mesmo.

class ApiError extends Error {
  constructor(message, status) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

async function send(method, path, init) {
  let res
  try {
    res = await fetch(`/api${path}`, { method, ...init })
  } catch {
    throw new ApiError('Não foi possível falar com o servidor. Ele está rodando?', 0)
  }

  if (res.status === 204) return null

  const text = await res.text()
  let payload = null
  if (text) {
    try {
      payload = JSON.parse(text)
    } catch {
      payload = null
    }
  }

  if (!res.ok) {
    throw new ApiError(payload?.error || `Erro ${res.status} do servidor.`, res.status)
  }
  return payload
}

function request(method, path, body) {
  return send(
    method,
    path,
    body === undefined
      ? {}
      : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) },
  )
}

// Envia o arquivo como ele é, sem passar por JSON nem por texto: é isso que
// preserva os acentos de uma planilha salva pelo Excel, que não grava em UTF-8
// — o backend é que descobre a codificação.
const postFile = (path, file) =>
  send('POST', path, { headers: { 'Content-Type': 'text/csv' }, body: file })

const get = (path) => request('GET', path)
const post = (path, body) => request('POST', path, body ?? {})
const put = (path, body) => request('PUT', path, body)
const del = (path) => request('DELETE', path)

export const api = {
  summary: () => get('/summary'),
  report: (from, to) => get(`/report?from=${from}&to=${to}`),

  listClients: () => get('/clients'),
  createClient: (c) => post('/clients', c),
  updateClient: (id, c) => put(`/clients/${id}`, c),
  deleteClient: (id) => del(`/clients/${id}`),
  importClients: (file, update) =>
    postFile(`/clients/import${update ? '?update=1' : ''}`, file),

  listServices: () => get('/services'),
  createService: (s) => post('/services', s),
  updateService: (id, s) => put(`/services/${id}`, s),
  deleteService: (id) => del(`/services/${id}`),
  importServices: (file, update) =>
    postFile(`/services/import${update ? '?update=1' : ''}`, file),

  listOrders: () => get('/orders'),
  createOrder: (o) => post('/orders', o),
  updateOrder: (id, o) => put(`/orders/${id}`, o),
  deleteOrder: (id) => del(`/orders/${id}`),

  // Trocar a etapa manda só a etapa: o pedido inteiro de volta reescreveria
  // os serviços à toa. As três devolvem o pedido já com a conta refeita.
  setOrderStatus: (id, status) => put(`/orders/${id}/status`, { status }),

  // Baixa da retirada de uma peça. deliveredAt vazio desmarca, para a baixa
  // feita por engano ter volta.
  //
  // `grupo` é a peça como as telas a mostram (ver groupItemsByPiece): o nome
  // mais a data própria dela. Os três juntos endereçam a peça no banco — pelo
  // nome só, duas peças sem nome sairiam do ateliê de uma vez.
  setPieceDelivered: (id, grupo, deliveredAt) =>
    put(`/orders/${id}/pieces/delivered`, {
      piece: grupo.peca,
      due: grupo.due,
      dueTime: grupo.dueTime,
      deliveredAt,
    }),

  // "A cliente levou devendo, de propósito": a data em que isso ficou
  // combinado. Vazio desfaz, e o pedido volta para a lista de conferência.
  setPayLater: (id, payLaterAt) => put(`/orders/${id}/pay-later`, { payLaterAt }),
  addPayment: (id, p) => post(`/orders/${id}/payments`, p),
  deletePayment: (id, paymentId) => del(`/orders/${id}/payments/${paymentId}`),

  listMessages: () => get('/messages'),
  createMessage: (m) => post('/messages', m),
  updateMessage: (id, m) => put(`/messages/${id}`, m),
  deleteMessage: (id) => del(`/messages/${id}`),
  restoreMessages: () => post('/messages/restore'),

  // As taxas da maquininha. A gravação manda a tabela inteira: a tela é o
  // retrato do que vale, e a forma que ela zerar perde a taxa em vez de ficar
  // descontando por uma linha que não aparece mais.
  listFees: () => get('/fees'),
  saveFees: (fees) => put('/fees', fees),

  listTransactions: () => get('/transactions'),
  createTransaction: (t) => post('/transactions', t),
  deleteTransaction: (id) => del(`/transactions/${id}`),

  exportBackup: () => get('/backup'),
  restoreBackup: (data) => post('/backup/restore', data),
  resetData: () => del('/data'),
}

export { ApiError }

<script>
  import Modal from '../lib/Modal.svelte'
  import { api } from '../lib/api.js'
  import { data, mutate } from '../lib/data.svelte.js'
  import {
    money,
    toCents,
    fromCents,
    fmtDate,
    today,
    faltaReceber,
    taxaCadastrada,
    taxaSobre,
    fmtPercentBp,
    aceitaParcelas,
    PARCELAS,
    FORMAS_DE_RECEBIMENTO,
  } from '../lib/format.js'

  let { order, onclose } = $props()

  // O pedido chega como estava quando a tela abriu. Depois de cada baixa, a
  // lista recarrega do servidor e é dela que vem a versão atual — sem isto, a
  // tela continuaria mostrando o saldo de antes do pagamento.
  const pedido = $derived(data.orders.find((o) => o.id === order.id) || order)
  const falta = $derived(faltaReceber(pedido))

  // O valor já vem preenchido com o que falta receber: o caso comum é a
  // cliente quitar o pedido, e aí é só confirmar. Para um sinal, ela apaga e
  // digita o que recebeu.
  const valorSugerido = () => {
    const resto = faltaReceber(pedido)
    return resto > 0 ? fromCents(resto) : ''
  }

  let form = $state({
    date: today(),
    value: valorSugerido(),
    method: 'Pix',
    notes: '',
    installments: 1,
    // O que caiu de verdade na conta, copiado do extrato. Vazio é o normal:
    // vale a taxa cadastrada. Ela só preenche quando o extrato vier diferente.
    net: '',
  })
  let saving = $state(false)
  let formError = $state(null)

  /* A conta da taxa feita à medida que ela digita, para o líquido aparecer
     antes de a baixa existir. É a conferência de quem passou o cartão e quer
     saber, na hora, quanto vai cair. */
  const parcelasDaForma = $derived(aceitaParcelas(form.method) ? form.installments : 1)
  const taxaBp = $derived(taxaCadastrada(data.fees, form.method, parcelasDaForma))
  const valorDigitado = $derived(toCents(form.value))
  const taxaPrevista = $derived(taxaSobre(valorDigitado, taxaBp))
  const liquidoCorrigido = $derived(String(form.net ?? '').trim() === '' ? null : toCents(form.net))
  const liquidoPrevisto = $derived(
    liquidoCorrigido === null ? valorDigitado - taxaPrevista : liquidoCorrigido,
  )

  async function salvar(event) {
    event.preventDefault()
    formError = null

    const valor = toCents(form.value)
    if (valor <= 0) {
      formError = 'Escreva quanto a cliente pagou.'
      return
    }
    if (!form.date) {
      formError = 'Escolha a data em que o pagamento foi recebido.'
      return
    }

    // O servidor recusa as duas, mas conferir aqui dá o aviso antes de a tela
    // piscar — e com o número dela na frente, que é o que deixa ver o erro.
    const liquido = String(form.net ?? '').trim() === '' ? null : toCents(form.net)
    if (liquido !== null && liquido < 0) {
      formError = 'O valor que caiu na conta não pode ser negativo.'
      return
    }
    if (liquido !== null && liquido > valor) {
      formError =
        'O valor que caiu na conta não pode ser maior que o valor recebido da cliente.'
      return
    }

    saving = true
    const ok = await mutate(() =>
      api.addPayment(pedido.id, {
        date: form.date,
        valueCents: valor,
        method: form.method,
        notes: form.notes.trim(),
        installments: aceitaParcelas(form.method) ? Number(form.installments) || 1 : 1,
        netOverrideCents: liquido,
      }),
    )
    saving = false

    if (!ok) {
      formError = data.error
      data.error = null
      return
    }
    // A tela fica aberta: ela confere o novo saldo e, se for o caso, lança
    // outra parcela sem ter de abrir tudo de novo.
    form = {
      date: today(),
      value: valorSugerido(),
      method: form.method,
      notes: '',
      installments: form.installments,
      net: '',
    }
  }

  async function excluir(pagamento) {
    if (!confirm(`Excluir a baixa de ${money(pagamento.valueCents)}?`)) return
    await mutate(() => api.deletePayment(pedido.id, pagamento.id))
  }
</script>

<Modal title={`Pagamentos do pedido #${pedido.number}`} {onclose}>
  <div class="pagamento-conta">
    <div>
      <span>Total do pedido</span>
      <strong>{money(pedido.totalCents)}</strong>
    </div>
    <div>
      <span>Já pago</span>
      <strong class="recebido">{money(pedido.paidCents)}</strong>
    </div>
    <div>
      <span>Falta receber</span>
      <strong class:devendo={falta > 0}>{money(falta)}</strong>
    </div>
  </div>

  {#if pedido.balanceCents < 0}
    <p class="field-dica">
      A cliente pagou {money(-pedido.balanceCents)} a mais do que o total do pedido.
    </p>
  {/if}

  <div class="section-title" style="margin-top:18px">
    <h2>Baixas lançadas</h2>
  </div>

  {#if pedido.payments.length}
    <div class="table-wrap">
      <table>
        <thead>
          <tr>
            <th>Data</th><th>Forma</th><th>Observação</th><th>Valor</th>
            <!-- A coluna do líquido só existe quando alguma baixa deste pedido
                 teve taxa: sem cartão nenhum ela repetiria a coluna do lado. -->
            {#if pedido.feeCents > 0}<th>Caiu na conta</th>{/if}
            <th></th>
          </tr>
        </thead>
        <tbody>
          {#each pedido.payments as p (p.id)}
            <tr>
              <td>{fmtDate(p.date)}</td>
              <td>
                {p.method || '—'}
                {#if p.installments > 1}
                  <span class="agenda-resumo">em {p.installments}×</span>
                {/if}
              </td>
              <td style="white-space:normal">{p.notes || '—'}</td>
              <td><b class="recebido">{money(p.valueCents)}</b></td>
              {#if pedido.feeCents > 0}
                <td>
                  {#if p.feeCents > 0}
                    <b class="recebido">{money(p.netCents)}</b>
                    <span class="agenda-resumo">
                      · −{money(p.feeCents)}
                      {p.netOverrideCents === null ? 'de taxa' : 'conferido no extrato'}
                    </span>
                  {:else}
                    <span class="agenda-resumo">valor cheio</span>
                  {/if}
                </td>
              {/if}
              <td>
                <button class="btn danger small" onclick={() => excluir(p)}>Excluir</button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>

    {#if pedido.feeCents > 0}
      <p class="field-dica">
        A maquininha ficou com <b>{money(pedido.feeCents)}</b> deste pedido: dos
        {money(pedido.paidCents)} que a cliente pagou, entraram
        <b>{money(pedido.netCents)}</b> na conta. O pedido continua quitado pelo
        valor cheio — a taxa é custo do ateliê, não dívida dela.
      </p>
    {/if}
  {:else}
    <div class="empty">
      Nenhum pagamento recebido neste pedido até agora.
    </div>
  {/if}

  <form onsubmit={salvar} style="margin-top:18px">
    <div class="section-title">
      <h2>Registrar um pagamento</h2>
    </div>

    <div class="grid2">
      <div class="form-group">
        <label for="pgv">Valor recebido (R$) *</label>
        <input id="pgv" type="number" min="0" step="0.01" bind:value={form.value} />
      </div>
      <div class="form-group">
        <label for="pgd">Data do pagamento *</label>
        <input id="pgd" type="date" bind:value={form.date} />
      </div>
    </div>

    <div class="grid2">
      <div class="form-group">
        <label for="pgf">Forma de pagamento</label>
        <select id="pgf" bind:value={form.method}>
          {#each FORMAS_DE_RECEBIMENTO as f (f)}
            <option value={f}>{f}</option>
          {/each}
        </select>
      </div>
      <div class="form-group">
        {#if aceitaParcelas(form.method)}
          <label for="pgp">Em quantas vezes</label>
          <!-- As parcelas só aparecem no crédito porque é a única forma que
               parcela, e porque a maquininha cobra uma taxa diferente para
               cada quantidade de vezes. -->
          <select id="pgp" bind:value={form.installments}>
            {#each PARCELAS as n (n)}
              <option value={n}>{n === 1 ? 'À vista (1×)' : `${n}×`}</option>
            {/each}
          </select>
        {:else}
          <label for="pgo2">Observação</label>
          <input id="pgo2" bind:value={form.notes} placeholder="Ex.: sinal da entrada" />
        {/if}
      </div>
    </div>

    {#if aceitaParcelas(form.method)}
      <div class="grid2">
        <div class="form-group">
          <label for="pgo">Observação</label>
          <input id="pgo" bind:value={form.notes} placeholder="Ex.: sinal da entrada" />
        </div>
        <div class="form-group">
          <label for="pgl">Caiu na conta (R$)</label>
          <input
            id="pgl"
            type="number"
            min="0"
            step="0.01"
            bind:value={form.net}
            placeholder="deixe em branco para usar a taxa"
          />
        </div>
      </div>
    {:else if form.method === 'Cartão de débito'}
      <div class="form-group">
        <label for="pgl2">Caiu na conta (R$)</label>
        <input
          id="pgl2"
          type="number"
          min="0"
          step="0.01"
          bind:value={form.net}
          placeholder="deixe em branco para usar a taxa"
        />
      </div>
    {/if}

    <!-- O líquido calculado na hora, enquanto ela digita: é o que deixa ver
         uma vírgula fora de lugar antes de a baixa existir. Só aparece quando
         há taxa ou correção — no Pix e no dinheiro não há o que mostrar. -->
    {#if valorDigitado > 0 && (taxaBp > 0 || liquidoCorrigido !== null)}
      <p class="field-dica">
        {#if liquidoCorrigido === null}
          Com a taxa de {fmtPercentBp(taxaBp)}, desta baixa de
          {money(valorDigitado)} devem entrar
          <b class="recebido">{money(liquidoPrevisto)}</b> na conta —
          {money(taxaPrevista)} ficam com a maquininha.
        {:else}
          Você anotou que caíram <b class="recebido">{money(liquidoPrevisto)}</b>
          dos {money(valorDigitado)} desta baixa: a taxa da maquininha foi
          {money(Math.max(valorDigitado - liquidoPrevisto, 0))}, e esse número
          vale no lugar da taxa cadastrada.
        {/if}
        O pedido é quitado pelo valor cheio de qualquer jeito.
      </p>
    {/if}

    {#if formError}
      <p class="field-error">{formError}</p>
    {/if}

    <div class="modal-foot">
      <button type="button" class="btn light" onclick={onclose}>Fechar</button>
      <button class="btn" disabled={saving}>
        {saving ? 'Registrando…' : 'Registrar pagamento'}
      </button>
    </div>
  </form>
</Modal>

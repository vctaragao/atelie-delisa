<script>
  /* As taxas da maquininha, como a Maria as vê no contrato dela.

     A tela é o retrato do que vale: ela digita as porcentagens, grava, e o
     que estiver aqui passa a descontar de toda baixa no cartão. Campo vazio
     ou zerado é "não cobra taxa", e é assim que o sistema nasce — enquanto
     ela não preencher, líquido e bruto são o mesmo número em todo lugar.

     As parcelas do crédito ficam numa tabela de 1x a 12x porque é assim que a
     maquininha cobra: uma porcentagem para cada quantidade de vezes. Ela
     preenche as que usa e deixa o resto em branco. */
  import { api } from '../lib/api.js'
  import { data, mutate } from '../lib/data.svelte.js'
  import {
    money,
    fmtPercentBp,
    toPercentBp,
    fromPercentBp,
    taxaSobre,
    taxaCadastrada,
    PARCELAS,
  } from '../lib/format.js'

  const DEBITO = 'Cartão de débito'
  const CREDITO = 'Cartão de crédito'

  /* O formulário nasce do que está gravado. Cada campo guarda o texto
     digitado, e não o número: apagar o campo tem de poder deixá-lo vazio
     enquanto ela digita, sem virar zero no meio da digitação. */
  function doBanco() {
    const campo = (forma, parcelas) => {
      // Sem trocar o ponto por vírgula: <input type="number"> não aceita
      // vírgula no value e o campo apareceria vazio com a taxa gravada.
      const bp = taxaCadastrada(data.fees, forma, parcelas)
      return bp > 0 ? String(fromPercentBp(bp)) : ''
    }
    return {
      debito: campo(DEBITO, 1),
      credito: Object.fromEntries(PARCELAS.map((n) => [n, campo(CREDITO, n)])),
    }
  }

  let form = $state(doBanco())
  let saving = $state(false)
  let formError = $state(null)
  let salvou = $state(false)

  /* Um valor de exemplo para ela conferir a conta sem fazer a conta: digitou
     3,15% e vê que de R$ 100 ficam R$ 96,85. É o jeito de perceber uma
     vírgula fora de lugar antes de o número contaminar o mês inteiro. */
  const EXEMPLO = 10000

  const linhas = $derived([
    { chave: 'debito', rotulo: 'Cartão de débito', valor: form.debito },
    ...PARCELAS.map((n) => ({
      chave: `credito-${n}`,
      rotulo: n === 1 ? 'Cartão de crédito à vista' : `Cartão de crédito em ${n}×`,
      valor: form.credito[n],
      parcelas: n,
    })),
  ])

  const preenchidas = $derived(linhas.filter((l) => toPercentBp(l.valor) > 0).length)

  /* As parcelas em branco no meio das preenchidas.

     Taxa em branco quer dizer "esta forma não cobra taxa", e para o Pix isso
     é verdade. Para o 4× do crédito, quando o 1× e o 12× estão preenchidos,
     é quase certo que é só uma linha que faltou copiar — e o estrago é
     silencioso: a baixa em 4× sairia sem desconto nenhum e o mês fecharia
     melhor do que foi, que é justamente o erro que a taxa veio corrigir.

     Por isso o aviso olha só o miolo: se a maior parcela preenchida é a 12ª,
     tudo que está em branco antes dela é buraco. Quem só usa o à vista não
     vê aviso nenhum, porque não há nada depois do 1× para formar buraco. */
  const buracos = $derived.by(() => {
    const cheias = PARCELAS.filter((n) => toPercentBp(form.credito[n]) > 0)
    if (cheias.length === 0) return []
    const maior = Math.max(...cheias)
    return PARCELAS.filter((n) => n < maior && toPercentBp(form.credito[n]) === 0)
  })

  function montarTaxas() {
    const fees = []
    const bpDebito = toPercentBp(form.debito)
    if (bpDebito > 0) fees.push({ method: DEBITO, installments: 1, percentBp: bpDebito })
    for (const n of PARCELAS) {
      const bp = toPercentBp(form.credito[n])
      if (bp > 0) fees.push({ method: CREDITO, installments: n, percentBp: bp })
    }
    return fees
  }

  async function salvar(event) {
    event.preventDefault()
    formError = null
    salvou = false

    for (const l of linhas) {
      const texto = String(l.valor ?? '').trim()
      if (texto === '') continue
      const bp = toPercentBp(texto)
      if (bp < 0 || bp > 10000) {
        formError = `A taxa de "${l.rotulo}" precisa estar entre 0% e 100%.`
        return
      }
    }

    saving = true
    const ok = await mutate(() => api.saveFees(montarTaxas()))
    saving = false

    if (!ok) {
      formError = data.error
      data.error = null
      return
    }
    form = doBanco()
    salvou = true
  }

  // Limpa os campos, e não o banco: só grava quando ela confirmar no botão.
  // Apagar de verdade num clique sem volta apagaria o trabalho de digitar doze
  // porcentagens.
  function limpar() {
    if (!confirm('Apagar as porcentagens desta tela? Nada muda até você gravar.')) return
    salvou = false
    form = { debito: '', credito: Object.fromEntries(PARCELAS.map((n) => [n, ''])) }
  }
</script>

<div class="notice">
  Estas são as porcentagens que a <b>maquininha desconta de cada venda</b> —
  elas estão no aplicativo ou no contrato da InfinitePay. Quando a cliente paga
  no cartão, o pedido continua quitado pelo valor cheio: a taxa é custo do
  ateliê, e não dívida dela. O que muda é o <b>valor líquido</b>, que passa a
  aparecer no Financeiro, nos Relatórios e na lista de pedidos.
  <br /><br />
  Pix e dinheiro entram inteiros, por isso não estão aqui. Deixar um campo em
  branco é dizer que aquela forma não cobra taxa.
  {#if preenchidas === 0}
    <br /><br />
    <b>Nenhuma taxa cadastrada ainda</b> — enquanto for assim, o líquido é
    igual ao valor cheio e nada no sistema muda de número.
  {/if}
</div>

{#if salvou}
  <div class="notice">
    Taxas gravadas. O líquido já está valendo nas outras telas — inclusive nas
    baixas lançadas antes de hoje, que passam a ser recalculadas por elas.
  </div>
{/if}

{#if buracos.length}
  <div class="notice error">
    Faltam as taxas do crédito em
    <b>{buracos.map((n) => `${n}×`).join(', ')}</b>.
    Campo em branco vale como <b>taxa zero</b>: uma baixa parcelada nessas
    vezes sairia sem desconto nenhum, e o mês fecharia melhor do que foi.
    Copie essas porcentagens do aplicativo da InfinitePay — ou, se você não
    parcela nessas vezes, pode deixar como está.
  </div>
{/if}

<form onsubmit={salvar}>
  <div class="card">
    <div class="section-title">
      <h2>Quanto a maquininha desconta</h2>
      <button type="button" class="btn light small" onclick={limpar}>Limpar tudo</button>
    </div>

    <div class="table-wrap">
      <table class="tabela-taxas">
        <thead>
          <tr>
            <th>Forma de pagamento</th>
            <th>Taxa</th>
            <th>Numa venda de {money(EXEMPLO)}, entram</th>
          </tr>
        </thead>
        <tbody>
          {#each linhas as l (l.chave)}
            {@const bp = toPercentBp(l.valor)}
            <tr>
              <td><label for="taxa-{l.chave}">{l.rotulo}</label></td>
              <td>
                <div class="campo-taxa">
                  <input
                    id="taxa-{l.chave}"
                    type="number"
                    min="0"
                    max="100"
                    step="0.01"
                    placeholder="0,00"
                    value={l.valor}
                    oninput={(e) => {
                      salvou = false
                      if (l.chave === 'debito') form.debito = e.currentTarget.value
                      else form.credito[l.parcelas] = e.currentTarget.value
                    }}
                  />
                  <span>%</span>
                </div>
              </td>
              <td>
                {#if bp > 0}
                  <b class="recebido">{money(EXEMPLO - taxaSobre(EXEMPLO, bp))}</b>
                  <span class="agenda-resumo">
                    · {money(taxaSobre(EXEMPLO, bp))} de taxa ({fmtPercentBp(bp)})
                  </span>
                {:else}
                  <span class="agenda-resumo">entra o valor cheio</span>
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>

    {#if formError}
      <p class="field-error">{formError}</p>
    {/if}

    <div class="modal-foot">
      <button class="btn" disabled={saving}>
        {saving ? 'Gravando…' : 'Gravar as taxas'}
      </button>
    </div>
  </div>
</form>

<div class="card" style="margin-top:18px">
  <div class="section-title">
    <h2>Quando o extrato vier diferente</h2>
  </div>
  <p class="field-dica" style="margin:0">
    A taxa cadastrada é uma conta, e conta aproxima. Se a InfinitePay depositar
    um valor diferente do que o sistema calculou, abra os
    <b>Pagamentos</b> do pedido e escreva no campo
    <b>“caiu na conta”</b> quanto entrou de verdade: aquele número passa a
    valer no lugar da taxa, só naquela baixa.
  </p>
</div>

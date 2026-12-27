<script>
  import Modal from '../lib/Modal.svelte'
  import PagamentoModal from './PagamentoModal.svelte'
  import { api } from '../lib/api.js'
  import { data, mutate } from '../lib/data.svelte.js'
  import {
    money,
    toCents,
    fmtDate,
    today,
    monthOf,
    shiftMonth,
    fmtMonthTitle,
    temSaldoAberto,
    faltaReceber,
    statusClass,
    precisaConferir,
    combinadoParaDepois,
    ultimaRetirada,
    FORMAS_DE_RECEBIMENTO,
  } from '../lib/format.js'

  let adding = $state(false)
  let saving = $state(false)
  let formError = $state(null)
  let form = $state(blank())

  /* O mês que a tela está mostrando.

     Os cartões do topo e o movimento do caixa são do mês escolhido, e não do
     ateliê inteiro desde que ele abriu: somar todos os meses dava um número
     que só crescia, e no dia 1º não havia como saber o que o mês novo tinha
     rendido. Aqui o mês vira do dia 1º para o dia 1º — é o fechamento que ela
     faz na prática.

     As três listas de baixo (conferir, levaram devendo e pagamentos
     pendentes) continuam mostrando tudo, de propósito: dívida não vira do mês
     junto com o calendário, e quem deve de outubro precisa continuar à vista
     em dezembro. */
  const hoje = today()
  let mes = $state(monthOf(hoje))

  /* Quem está devendo, do mais antigo para o mais novo.

     O "Total pendente" lá em cima sempre mostrou o valor, e só o valor: para
     saber de quem era aquele dinheiro, ela tinha de abrir a lista de ordens e
     conferir pedido por pedido. Esta tabela é a conta aberta — a soma dos
     valores daqui é exatamente o que o cartão mostra.

     Mais antigo primeiro porque é o que está parado há mais tempo, e é por
     ele que se começa a cobrar. */
  const maisAntigoPrimeiro = (a, b) =>
    a.date === b.date ? Number(a.number) - Number(b.number) : a.date < b.date ? -1 : 1

  const pendentes = $derived(data.orders.filter(temSaldoAberto).sort(maisAntigoPrimeiro))

  /* A conferência: peça já fora do ateliê e saldo aberto que ninguém
     confirmou.

     Este é o remédio para a cobrança repetida. O trabalho do ateliê é manual
     e o pagamento acontece no balcão: vez ou outra a cliente paga em dinheiro,
     leva a peça, e a baixa não é lançada no meio do atendimento. Dias depois a
     tela mostra "a receber" e a mesma cliente é cobrada de novo.

     O sistema não tem como saber quem pagou — mas tem como saber de quem a
     dúvida é razoável, e é esta lista: a peça saiu, o dinheiro não consta, e
     ninguém disse "ela levou devendo". Por construção é uma lista curta, de
     revisar no fim do dia, enquanto ela ainda lembra de quem pagou em
     dinheiro.

     Quem já foi conferido sai daqui: ou entra uma baixa, ou fica registrado
     como combinado para depois. */
  const aConferir = $derived(data.orders.filter(precisaConferir).sort(maisAntigoPrimeiro))

  const totalAConferir = $derived(
    aConferir.reduce((soma, o) => soma + faltaReceber(o), 0),
  )

  /* As clientes que levaram devendo, de combinado. Não é pendência de
     conferência — é dívida que ela já sabe que existe —, mas fica à vista
     logo abaixo para a conferência ter um "desfazer": marcado por engano, o
     pedido tem de poder voltar para a lista de cima. */
  const combinados = $derived(
    data.orders.filter(combinadoParaDepois).sort(maisAntigoPrimeiro),
  )

  let pagando = $state(null)

  /** "Ela levou devendo mesmo": o saldo continua, a dúvida acaba. */
  async function confirmarDivida(order) {
    await mutate(() => api.setPayLater(order.id, today()))
  }

  /** Desfaz o combinado, e o pedido volta para a lista de conferência. */
  async function desfazerCombinado(order) {
    await mutate(() => api.setPayLater(order.id, ''))
  }

  /**
   * O movimento do caixa: os lançamentos escritos à mão e as baixas dos
   * pedidos, na mesma lista, do mais recente para o mais antigo.
   *
   * As baixas aparecem aqui porque elas são dinheiro que entrou de verdade e
   * já contam no "total recebido" — sem elas na lista, a soma lá em cima não
   * bateria com nada do que se vê embaixo. Elas não se editam daqui: quem
   * manda numa baixa é o pedido dela.
   */
  const lancamentos = $derived.by(() => {
    const dosPedidos = data.orders.flatMap((o) =>
      (o.payments || []).map((p) => ({
        chave: `pagamento-${p.id}`,
        date: p.date,
        descricao: `Pedido #${o.number} — ${o.clientName}`,
        detalhe: p.notes,
        type: 'entrada',
        valueCents: p.valueCents,
        payment: p.method,
        parcelas: p.installments,
        // A taxa da maquininha vem pronta do servidor, já resolvida entre a
        // porcentagem cadastrada e a correção do extrato.
        feeCents: p.feeCents,
        netCents: p.netCents,
        doPedido: true,
      })),
    )
    /* O lançamento escrito à mão entra pelo valor que ela digitou: líquido
       igual ao cheio, taxa zero.

       A taxa desconta só das baixas dos pedidos, que é onde a maquininha
       passa. Aqui ela está anotando o que entrou ou saiu já como entrou ou
       saiu — e uma saída paga no cartão é ela pagando alguém, não a
       InfinitePay cobrando dela. Descontar os dois pelo mesmo caminho faria o
       mês fechar com uma taxa que não existiu. */
    const manuais = data.transactions.map((t) => ({
      chave: `lancamento-${t.id}`,
      date: t.date,
      descricao: t.description,
      detalhe: '',
      type: t.type,
      valueCents: t.valueCents,
      payment: t.payment,
      parcelas: 1,
      feeCents: 0,
      netCents: t.valueCents,
      doPedido: false,
      original: t,
    }))
    return [...dosPedidos, ...manuais].sort((a, b) =>
      a.date === b.date ? 0 : a.date < b.date ? 1 : -1,
    )
  })

  /* O movimento do mês escolhido, que é o que a tela inteira mostra daqui
     para baixo: os cartões, as pílulas das formas de pagamento e a tabela.
     Separar aqui, num lugar só, é o que mantém os três contando a mesma
     coisa. */
  const doMes = $derived(lancamentos.filter((l) => monthOf(l.date) === mes))

  const entrouNoMes = $derived(
    doMes.filter((l) => l.type === 'entrada').reduce((soma, l) => soma + l.valueCents, 0),
  )
  const saiuNoMes = $derived(
    doMes.filter((l) => l.type !== 'entrada').reduce((soma, l) => soma + l.valueCents, 0),
  )

  /* A parte da maquininha e o que sobrou dela, no mês escolhido.

     "Recebido no mês" continua sendo o valor cheio, de propósito: é o que as
     clientes pagaram, e é o número que bate com os pedidos. O líquido vem
     logo abaixo, e a diferença entre os dois é a taxa — as três linhas juntas
     é que mostram o tamanho da maquininha no mês.

     Mês sem cartão nenhum tem taxa zero, e aí a tela não mostra nada disso:
     seria uma linha dizendo que o líquido é igual ao cheio. */
  const taxaDoMes = $derived(
    doMes.filter((l) => l.type === 'entrada').reduce((soma, l) => soma + l.feeCents, 0),
  )
  const entrouLiquidoNoMes = $derived(entrouNoMes - taxaDoMes)

  /* O que ainda falta receber dos pedidos que entraram no mês.

     O corte é pela data de entrada do pedido, igual ao da tela de Relatórios:
     o trabalho pertence ao mês em que a peça chegou ao ateliê, mesmo que a
     cliente só venha pagar no mês seguinte.

     O que falta dos outros meses não some da tela — vai no rodapé do cartão e
     continua inteiro na lista de pagamentos pendentes. Zerar a conta no dia
     1º é para enxergar o mês; esquecer quem deve, não. */
  const pendentesDoMes = $derived(pendentes.filter((o) => monthOf(o.date) === mes))

  const somaDoQueFalta = (lista) => lista.reduce((soma, o) => soma + faltaReceber(o), 0)

  const aReceberDoMes = $derived(somaDoQueFalta(pendentesDoMes))
  const aReceberDeOutrosMeses = $derived(somaDoQueFalta(pendentes) - aReceberDoMes)

  /* O movimento separado por forma de pagamento — Pix, dinheiro, cartão.
     É a conferência do fim do dia: quanto entrou pela máquina, quanto caiu na
     conta, quanto está na gaveta. Antes a forma só aparecia numa coluna da
     tabela, e somar o Pix do mês significava ler linha por linha.

     As contas saem dos mesmos lançamentos da lista, então o que as pílulas
     somam é exatamente o que a tabela mostra quando se clica nelas. */
  const SEM_FORMA = 'Sem forma anotada'

  const formaDe = (l) => (l.payment || '').trim() || SEM_FORMA

  let forma = $state('')

  const porForma = $derived.by(() => {
    const contas = new Map()
    for (const l of doMes) {
      const f = formaDe(l)
      const c = contas.get(f) ?? { forma: f, quantos: 0, entrou: 0, saiu: 0, taxa: 0 }
      c.quantos++
      if (l.type === 'entrada') {
        c.entrou += l.valueCents
        c.taxa += l.feeCents
      } else c.saiu += l.valueCents
      contas.set(f, c)
    }

    /* As formas que o ateliê usa primeiro, na ordem em que aparecem nos
       formulários, para a fileira não dançar a cada pagamento novo. Depois
       vêm formas antigas que não estão mais na lista — dado gravado não se
       esconde — e por último o que ficou sem anotar. */
    const conhecidas = FORMAS_DE_RECEBIMENTO.filter((f) => contas.has(f))
    const outras = [...contas.keys()]
      .filter((f) => f !== SEM_FORMA && !FORMAS_DE_RECEBIMENTO.includes(f))
      .sort((a, b) => a.localeCompare(b, 'pt-BR'))
    const semForma = contas.has(SEM_FORMA) ? [SEM_FORMA] : []

    return [...conhecidas, ...outras, ...semForma].map((f) => contas.get(f))
  })

  /* A forma escolhida só vale enquanto existir algum lançamento nela. Se ela
     excluir o último lançamento em dinheiro, a pílula desaparece e a lista
     volta a mostrar tudo, em vez de ficar vazia sem explicação. */
  const formaAtiva = $derived(
    porForma.some((c) => c.forma === forma) ? forma : '',
  )

  const escolhida = $derived(porForma.find((c) => c.forma === formaAtiva))

  const doFiltro = $derived(
    formaAtiva ? doMes.filter((l) => formaDe(l) === formaAtiva) : doMes,
  )

  function blank() {
    return { date: today(), type: 'entrada', description: '', value: '', payment: 'Pix' }
  }

  function open() {
    form = blank()
    formError = null
    adding = true
  }

  async function save(event) {
    event.preventDefault()
    formError = null

    saving = true
    const ok = await mutate(() =>
      api.createTransaction({
        date: form.date,
        type: form.type,
        description: form.description,
        valueCents: toCents(form.value),
        payment: form.payment,
      }),
    )
    saving = false
    if (ok) {
      adding = false
    } else {
      // Mostra o erro dentro do formulário, não no aviso global do topo.
      formError = data.error
      data.error = null
    }
  }

  async function remove(tx) {
    if (!confirm('Excluir este lançamento?')) return
    await mutate(() => api.deleteTransaction(tx.id))
  }
</script>

<!-- O botão de lançar fica aqui, no alto, como o "+ Novo cliente" em Clientes
     e o "+ Novo serviço" em Serviços: é onde ela já aprendeu a procurar o
     botão de cadastrar de cada tela. Antes ele estava no meio da página,
     grudado embaixo da tabela de pagamentos pendentes, e parecia ser dela.

     Por ter botão próprio, esta tela não mostra mais o "+ Novo pedido" do
     topo — ver `botaoProprio` no App.svelte. Dois botões de cadastrar coisas
     diferentes lado a lado é convite para clicar no errado. -->
<div class="toolbar">
  <!-- A mesma navegação de mês da Agenda, com os mesmos ‹ › e o mesmo botão
       de voltar para o mês corrente: é o jeito de trocar de mês que ela já
       conhece de lá. -->
  <div class="cal-nav">
    <button
      class="btn light small"
      aria-label="Mês anterior"
      onclick={() => (mes = shiftMonth(mes, -1))}
    >
      ‹
    </button>
    <h2>{fmtMonthTitle(mes)}</h2>
    <button
      class="btn light small"
      aria-label="Mês seguinte"
      onclick={() => (mes = shiftMonth(mes, 1))}
    >
      ›
    </button>
    {#if mes !== monthOf(hoje)}
      <button class="btn light small" onclick={() => (mes = monthOf(hoje))}>Este mês</button>
    {/if}
  </div>
  <span style="flex:1"></span>
  <button class="btn" onclick={open}>+ Lançamento</button>
</div>

<div class="cards">
  <div class="card">
    <div class="metric-label">Recebido no mês</div>
    <div class="metric">{money(entrouNoMes)}</div>
    <div class="metric-rodape">
      {doMes.length === 1 ? '1 lançamento' : `${doMes.length} lançamentos`} em
      {fmtMonthTitle(mes).toLowerCase()}
      <!-- O valor cheio é o que as clientes pagaram; o líquido é o que entrou
           na conta. Mês sem cartão não mostra nada disto. -->
      {#if taxaDoMes > 0}
        <br />
        <b class="liquido">{money(entrouLiquidoNoMes)} líquido</b>
        · −{money(taxaDoMes)} de taxa da maquininha
      {/if}
    </div>
  </div>
  <div class="card">
    <div class="metric-label">A receber do mês</div>
    <div class="metric gold">{money(aReceberDoMes)}</div>
    <div class="metric-rodape">
      {pendentesDoMes.length === 1 ? '1 pedido' : `${pendentesDoMes.length} pedidos`}
      do mês
      <!-- O que ficou dos outros meses não desaparece por causa da virada do
           dia 1º: fica aqui, à vista, e inteiro na lista de pendentes. -->
      {#if aReceberDeOutrosMeses > 0}
        · <b>+ {money(aReceberDeOutrosMeses)}</b> de outros meses
      {/if}
    </div>
  </div>
  <div class="card">
    <div class="metric-label">Despesas no mês</div>
    <div class="metric">{money(saiuNoMes)}</div>
  </div>
  <div class="card">
    <div class="metric-label">Saldo do mês</div>
    <div class="metric">{money(entrouNoMes - saiuNoMes)}</div>
    <div class="metric-rodape">
      o que entrou menos o que saiu no mês
      {#if taxaDoMes > 0}
        <br />
        <b class="liquido">{money(entrouLiquidoNoMes - saiuNoMes)}</b>
        descontando a taxa da maquininha
      {/if}
    </div>
  </div>
</div>

<!-- A conferência vem antes dos pagamentos pendentes de propósito: pendente é
     o que ela sabe que está devendo, e isto é o que ela ainda não sabe. -->
{#if aConferir.length}
  <div class="card">
    <div class="section-title">
      <h2>Conferir pagamentos</h2>
      <span class="agenda-resumo">
        {aConferir.length === 1 ? '1 pedido' : `${aConferir.length} pedidos`} ·
        {money(totalAConferir)}
      </span>
    </div>

    <div class="notice">
      Estas peças já saíram do ateliê e o pagamento não consta no sistema. Pode
      ser que a cliente esteja devendo — ou que o dinheiro tenha entrado no
      balcão e a baixa não tenha sido lançada no meio do atendimento. Confira
      uma por uma: <b>lance o pagamento</b> ou diga que ela <b>levou devendo</b>.
      É o que evita cobrar quem já pagou.
    </div>

    <div class="table-wrap">
      <table>
        <thead>
          <tr>
            <th>Pedido</th><th>Cliente</th><th>Saiu em</th><th>Etapa</th>
            <th>Total</th><th>Já pago</th><th>Falta</th><th></th>
          </tr>
        </thead>
        <tbody>
          {#each aConferir as o (o.id)}
            <tr>
              <td><b>#{o.number}</b></td>
              <td style="white-space:normal">{o.clientName}</td>
              <td>
                <!-- O dia em que a última peça saiu. O pedido movido direto
                     para "Entregue", sem marcar as peças, não tem essa data:
                     vale a data combinada da entrega. -->
                {#if ultimaRetirada(o)}
                  {fmtDate(ultimaRetirada(o))}
                {:else}
                  <span class="agenda-resumo">entrega {fmtDate(o.due)}</span>
                {/if}
              </td>
              <td><span class="badge {statusClass(o.status)}">{o.status}</span></td>
              <td>{money(o.totalCents)}</td>
              <td>
                {#if o.paidCents > 0}
                  {money(o.paidCents)}
                {:else}
                  <span class="agenda-resumo">nada ainda</span>
                {/if}
              </td>
              <td><b class="devendo">{money(faltaReceber(o))}</b></td>
              <td>
                <div class="actions">
                  <button class="btn small" onclick={() => (pagando = o)}>
                    Lançar pagamento
                  </button>
                  <button
                    class="btn light small"
                    onclick={() => confirmarDivida(o)}
                    title="A cliente levou a peça sem pagar, e isso foi combinado"
                  >
                    Levou devendo
                  </button>
                </div>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  </div>
{/if}

{#if combinados.length}
  <div class="card">
    <div class="section-title">
      <h2>Levaram devendo, de combinado</h2>
      <span class="agenda-resumo">
        {combinados.length === 1 ? '1 pedido' : `${combinados.length} pedidos`} ·
        {money(combinados.reduce((soma, o) => soma + faltaReceber(o), 0))}
      </span>
    </div>

    <div class="table-wrap">
      <table>
        <thead>
          <tr>
            <th>Pedido</th><th>Cliente</th><th>Combinado em</th><th>Falta</th><th></th>
          </tr>
        </thead>
        <tbody>
          {#each combinados as o (o.id)}
            <tr>
              <td><b>#{o.number}</b></td>
              <td style="white-space:normal">{o.clientName}</td>
              <td>{fmtDate(o.payLaterAt)}</td>
              <td><b class="devendo">{money(faltaReceber(o))}</b></td>
              <td>
                <div class="actions">
                  <button class="btn small" onclick={() => (pagando = o)}>
                    Lançar pagamento
                  </button>
                  <!-- Marcado por engano tem volta: sem isto, um clique errado
                       tiraria o pedido da conferência para sempre. -->
                  <button class="btn light small" onclick={() => desfazerCombinado(o)}>
                    Não foi combinado
                  </button>
                </div>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <p class="field-dica">
      Estas você já conferiu: a peça saiu e ficou combinado que a cliente paga
      depois. Elas continuam no <b>Total pendente</b>, porque o dinheiro ainda
      não entrou.
    </p>
  </div>
{/if}

<div class="card">
  <div class="section-title">
    <h2>Pagamentos pendentes</h2>
    <span class="agenda-resumo">
      {#if pendentes.length}
        {pendentes.length === 1 ? '1 pedido' : `${pendentes.length} pedidos`} ·
        {money(pendentes.reduce((soma, o) => soma + faltaReceber(o), 0))} a receber
      {/if}
    </span>
  </div>

  {#if pendentes.length}
    <div class="table-wrap">
      <table>
        <thead>
          <tr>
            <th>Entrada</th><th>Pedido</th><th>Cliente</th><th>Entrega</th>
            <th>Etapa</th><th>Total</th><th>Já pago</th><th>Falta</th>
          </tr>
        </thead>
        <tbody>
          {#each pendentes as o (o.id)}
            <tr>
              <td>{fmtDate(o.date)}</td>
              <td><b>#{o.number}</b></td>
              <td style="white-space:normal">{o.clientName}</td>
              <td>{fmtDate(o.due)}</td>
              <td><span class="badge {statusClass(o.status)}">{o.status}</span></td>
              <td>{money(o.totalCents)}</td>
              <td>
                {#if o.paidCents > 0}
                  {money(o.paidCents)}
                {:else}
                  <span class="agenda-resumo">nada ainda</span>
                {/if}
              </td>
              <td><b class="devendo">{money(faltaReceber(o))}</b></td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <p class="field-dica">
      Esta lista é de todos os meses, e não só do mês escolhido lá em cima:
      quem deve de um mês atrás continua aqui até pagar. Do mais antigo para o
      mais novo — é por ele que se começa a cobrar. A baixa de cada pagamento
      é dada no botão <b>Pagamentos</b> do pedido, na tela de Ordens, onde o
      filtro <b>A receber</b> mostra esta mesma lista.
      Pedido cancelado não entra aqui.
    </p>
  {:else}
    <p class="empty">Nenhum pagamento pendente — está tudo recebido.</p>
  {/if}
</div>

<div class="card">
  <div class="section-title">
    <h2>Movimento do caixa — {fmtMonthTitle(mes)}</h2>
    <span class="agenda-resumo">
      {doMes.length === 1 ? '1 lançamento' : `${doMes.length} lançamentos`} no mês
    </span>
  </div>

  <!-- Cada pílula mostra quanto entrou por aquela forma no mês, e clicar
       deixa na tabela só o movimento dela. As pílulas, os cartões lá em cima
       e esta tabela contam o mesmo mês: a soma das pílulas é o "Recebido no
       mês". -->
  {#if porForma.length}
    <div class="etapas" role="group" aria-label="Filtrar por forma de pagamento">
      <button
        class="etapa"
        class:ativa={formaAtiva === ''}
        onclick={() => (forma = '')}
        title="Mostrar todo o movimento do caixa"
      >
        Todas as formas
        <span class="etapa-conta">{money(entrouNoMes)}</span>
      </button>

      {#each porForma as c (c.forma)}
        <button
          class="etapa"
          class:ativa={formaAtiva === c.forma}
          onclick={() => (forma = c.forma)}
          title="{c.quantos === 1 ? '1 lançamento' : `${c.quantos} lançamentos`} em {c.forma}"
        >
          {c.forma}
          <span class="etapa-conta">{money(c.entrou)}</span>
        </button>
      {/each}
    </div>
  {/if}

  {#if formaAtiva}
    <div class="notice">
      Mostrando só o movimento em <b>{formaAtiva}</b>:
      <b>{escolhida.quantos}</b>
      {escolhida.quantos === 1 ? 'lançamento' : 'lançamentos'},
      <b>{money(escolhida.entrou)}</b> que entrou{#if escolhida.saiu}
        e <b>{money(escolhida.saiu)}</b> que saiu{/if}.
      {#if escolhida.taxa > 0}
        A maquininha ficou com <b>{money(escolhida.taxa)}</b>, então entraram
        <b class="liquido">{money(escolhida.entrou - escolhida.taxa)}</b> na conta.
      {/if}
    </div>
  {/if}

  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          <th>Data</th><th>Descrição</th><th>Tipo</th><th>Forma</th><th>Valor</th>
          <!-- A coluna do líquido só existe no mês em que houve cartão: nos
               outros ela repetiria a coluna ao lado, linha por linha. -->
          {#if taxaDoMes > 0}<th>Entrou na conta</th>{/if}
          <th></th>
        </tr>
      </thead>
      <tbody>
        {#each doFiltro as l (l.chave)}
          <tr>
            <td>{fmtDate(l.date)}</td>
            <td style="white-space:normal">
              {l.descricao}
              {#if l.detalhe}<br /><span class="agenda-resumo">{l.detalhe}</span>{/if}
            </td>
            <td>
              <span class={l.type === 'entrada' ? 'money-in' : 'money-out'}>
                {l.type === 'entrada' ? 'Entrada' : 'Saída'}
              </span>
            </td>
            <td>
              {l.payment || '—'}
              {#if l.parcelas > 1}
                <span class="agenda-resumo">em {l.parcelas}×</span>
              {/if}
            </td>
            <td>{money(l.valueCents)}</td>
            {#if taxaDoMes > 0}
              <td>
                {#if l.feeCents > 0}
                  <b class="liquido">{money(l.netCents)}</b>
                  <span class="agenda-resumo">· −{money(l.feeCents)}</span>
                {:else}
                  <span class="agenda-resumo">—</span>
                {/if}
              </td>
            {/if}
            <td>
              {#if l.doPedido}
                <span class="agenda-resumo">baixa do pedido</span>
              {:else}
                <button class="btn danger small" onclick={() => remove(l.original)}>
                  Excluir
                </button>
              {/if}
            </td>
          </tr>
        {:else}
          <tr>
            <td colspan={taxaDoMes > 0 ? 7 : 6} class="empty">
              Nenhum movimento em {fmtMonthTitle(mes).toLowerCase()}. Os pagamentos
              que você der baixa nos pedidos aparecem aqui sozinhos, no mês em
              que o dinheiro entrou.
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
</div>

{#if pagando}
  <PagamentoModal order={pagando} onclose={() => (pagando = null)} />
{/if}

{#if adding}
  <Modal title="Novo lançamento" onclose={() => (adding = false)}>
    <form onsubmit={save}>
      <div class="grid2">
        <div class="form-group">
          <label for="td">Data *</label>
          <input id="td" type="date" bind:value={form.date} required />
        </div>
        <div class="form-group">
          <label for="tt">Tipo</label>
          <select id="tt" bind:value={form.type}>
            <option value="entrada">Entrada</option>
            <option value="saida">Saída</option>
          </select>
        </div>
      </div>
      <div class="form-group">
        <label for="tds">Descrição *</label>
        <input id="tds" bind:value={form.description} required placeholder="Ex.: Compra de linha" />
      </div>
      <div class="grid2">
        <div class="form-group">
          <label for="tv">Valor (R$) *</label>
          <input id="tv" type="number" min="0" step="0.01" bind:value={form.value} required />
        </div>
        <div class="form-group">
          <label for="tp">Forma de pagamento</label>
          <!-- As mesmas formas da baixa de um pedido, e não uma lista à
               parte: "Cartão" aqui e "Cartão de crédito" na baixa viravam
               duas pílulas diferentes para o mesmo cartão no filtro acima. -->
          <select id="tp" bind:value={form.payment}>
            {#each FORMAS_DE_RECEBIMENTO as f (f)}
              <option>{f}</option>
            {/each}
            <option>Outro</option>
          </select>
        </div>
      </div>

      {#if formError}
        <p class="field-error">{formError}</p>
      {/if}

      <div class="modal-foot">
        <button type="button" class="btn light" onclick={() => (adding = false)}>Cancelar</button>
        <button class="btn" disabled={saving}>{saving ? 'Salvando…' : 'Salvar lançamento'}</button>
      </div>
    </form>
  </Modal>
{/if}

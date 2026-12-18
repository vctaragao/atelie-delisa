<script>
  import Modal from '../lib/Modal.svelte'
  import EscolherServico from '../lib/EscolherServico.svelte'
  import { api } from '../lib/api.js'
  import { data, refresh } from '../lib/data.svelte.js'
  import { cupom } from '../lib/cupom.js'
  import {
    money,
    toCents,
    fromCents,
    groupItemsByPiece,
    today,
    fmtDate,
    fmtDateTime,
    orderAmounts,
    prazoEmHoras,
    statusClass,
    faltaReceber,
    ORDER_STATUSES,
    PAYMENT_METHODS,
    URGENCIA_HORAS,
    URGENCIA_PADRAO,
  } from '../lib/format.js'

  let { order = null, onclose } = $props()

  const editing = order !== null

  // Cópia local do pedido. Os preços viram reais para caber nos inputs e
  // voltam a centavos ao salvar.
  let form = $state({
    clientId: order?.clientId ?? data.clients[0]?.id ?? 0,
    date: order?.date || today(),
    due: order?.due || '',
    dueTime: order?.dueTime || '',
    status: order?.status || ORDER_STATUSES[0],
    payment: order?.payment || PAYMENT_METHODS[0],
    // Só no pedido novo: é o dinheiro que a cliente deixa no balcão junto
    // com a peça. Num pedido que já existe, a baixa é lançada pela tela de
    // pagamentos, que guarda a data e a forma de cada recebimento.
    recebido: '',
    notes: order?.notes || '',
    discountPercent: order?.discountPercent ?? 0,
    rushPercent: order?.rushPercent ?? 0,
    // O formulário trabalha por peça de roupa: cada peça com os serviços que
    // vão nela. No banco continua um serviço por linha, cada um guardando o
    // nome da sua peça — a montagem e o desmonte ficam nas duas funções
    // abaixo.
    pecas: agruparPorPeca(order?.items),
  })

  function servicoVazio() {
    return { serviceId: null, name: '', qty: 1, price: 0 }
  }

  /** Monta os blocos do formulário a partir dos itens gravados no pedido.

      Um bloco é uma peça como o resto do sistema a entende (ver
      groupItemsByPiece): o nome mais a entrega combinada para ela. Agrupar só
      pelo nome juntava duas peças sem nome — ou duas de mesmo nome — num
      bloco só, e o bloco fica com a data do primeiro serviço: abrir e salvar
      o pedido apagava a data da outra peça.

      A entrega e a retirada são da peça, e no banco estão repetidas em cada
      serviço dela: aqui voltam a ser uma por bloco, lidas do primeiro serviço
      que chegou. */
  function agruparPorPeca(items) {
    if (!items?.length) return [{ ...pecaVazia(), servicos: [servicoVazio()] }]

    return groupItemsByPiece(items).map((g) => ({
      nome: g.peca,
      due: g.due,
      dueTime: g.dueTime,
      deliveredAt: g.itens[0].deliveredAt || '',
      servicos: g.itens.map((i) => ({
        serviceId: i.serviceId,
        name: i.name,
        qty: i.qty,
        price: fromCents(i.priceCents),
      })),
    }))
  }

  function pecaVazia() {
    return { nome: '', due: '', dueTime: '', deliveredAt: '' }
  }

  /* Marca ou desmarca a retirada da peça. Guarda o dia, e não um sim/não,
     porque depois ela precisa saber quando a peça saiu — e o dia que vale é
     hoje, que é quando a cliente está no balcão levando a peça.

     Só mexe no formulário: a gravação acontece ao salvar o pedido, junto com
     o resto. Quem dá baixa com a cliente na frente, sem abrir o pedido, usa o
     botão da agenda ou da lista de ordens. */
  function marcarRetirada(peca, levou) {
    peca.deliveredAt = levou ? today() : ''
  }

  /** Desmonta os blocos de volta em uma lista de serviços, cada um com a sua
      peça. A ordem das peças e dos serviços dentro delas é preservada.

      A entrega e a retirada do bloco vão repetidas em todos os serviços dele.
      Elas precisam ir junto na gravação: salvar o pedido troca todos os itens
      pelos que chegam, então um campo que não voltar daqui é um campo apagado
      — ela mudaria um preço e perderia a peça que a cliente já levou. */
  function servicosDoFormulario() {
    const lista = []
    for (const peca of form.pecas) {
      const due = (peca.due || '').trim()
      for (const s of peca.servicos) {
        lista.push({
          serviceId: s.serviceId,
          name: (s.name || '').trim() || 'Serviço personalizado',
          piece: (peca.nome || '').trim(),
          qty: Number(s.qty) || 1,
          priceCents: toCents(s.price),
          due,
          // Hora sem dia não tem onde aparecer na agenda; o backend descarta
          // do mesmo jeito, e mandar já limpo evita a tela mostrar uma hora
          // que não foi gravada.
          dueTime: due ? (peca.dueTime || '').trim() : '',
          deliveredAt: (peca.deliveredAt || '').trim(),
        })
      }
    }
    return lista
  }

  /* Sugestões para o campo da peça. A lista é só um atalho de digitação: o
     campo continua aceitando qualquer coisa, porque a cliente chega com
     "jaqueta de couro" e nenhuma lista fechada daria conta. */
  const PECAS_COMUNS = [
    'Calça jeans', 'Calça social', 'Vestido', 'Saia', 'Camisa', 'Blusa',
    'Blazer', 'Terno', 'Jaqueta', 'Casaco', 'Uniforme', 'Cortina',
  ]

  // As peças que ela já usou em outros pedidos vêm junto: com o tempo, a
  // lista passa a falar o vocabulário do ateliê.
  const sugestoesDePeca = $derived.by(() => {
    const usadas = new Set()
    for (const o of data.orders) {
      for (const i of o.items || []) {
        if (i.piece) usadas.add(i.piece)
      }
    }
    for (const p of PECAS_COMUNS) usadas.add(p)
    return [...usadas].sort((a, b) => a.localeCompare(b, 'pt-BR'))
  })

  /* As categorias que já existem na tabela de preços, para o cadastro de
     serviço reaproveitar o nome em vez de criar "Conserto", "Consertos" e
     "conserto" como três categorias diferentes. */
  const categoriasDeServico = $derived.by(() => {
    const usadas = new Set()
    for (const s of data.services) {
      if (s.category) usadas.add(s.category)
    }
    return [...usadas].sort((a, b) => a.localeCompare(b, 'pt-BR'))
  })

  let saving = $state(false)
  let formError = $state(null)

  /* Cadastro da cliente sem sair do pedido. A cliente nova chega no balcão
     junto com a peça; mandar a Maria até a tela de Clientes e voltar faria
     ela perder o que já tinha digitado aqui.
     novoCliente: null = fechado. */
  let novoCliente = $state(null)
  let salvandoCliente = $state(false)
  let erroCliente = $state(null)
  let campoNomeCliente = $state(null)

  function abrirNovoCliente() {
    erroCliente = null
    novoCliente = { name: '', phone: '', address: '' }
    // Deixa o cursor no nome, para ela já começar a digitar.
    requestAnimationFrame(() => campoNomeCliente?.focus())
  }

  async function salvarNovoCliente() {
    erroCliente = null
    const name = novoCliente.name.trim()
    if (!name) {
      erroCliente = 'Escreva o nome da cliente.'
      campoNomeCliente?.focus()
      return
    }

    salvandoCliente = true
    try {
      const criada = await api.createClient({
        name,
        phone: novoCliente.phone.trim(),
        address: novoCliente.address.trim(),
        notes: '',
      })
      await refresh()
      // Já escolhida no pedido: foi para isso que ela cadastrou aqui.
      form.clientId = criada.id
      novoCliente = null
    } catch (err) {
      erroCliente = err.message
    } finally {
      salvandoCliente = false
    }
  }

  /* Enter dentro do cadastro salva a cliente. Sem isto o Enter chegaria ao
     formulário do pedido e tentaria salvar o pedido pela metade. */
  function teclaNoCadastro(event) {
    if (event.key !== 'Enter') return
    event.preventDefault()
    salvarNovoCliente()
  }

  /* Cadastro de serviço na tabela de preços sem sair do pedido, pela mesma
     razão do cadastro da cliente: o serviço que ela ainda não tinha na tabela
     aparece com a peça na mão, e ir até a tela de Serviços e voltar custaria
     o pedido meio preenchido.

     `alvo` é a própria linha de serviço do pedido que pediu o cadastro — é
     nela que o serviço recém-criado entra, que foi o motivo de cadastrar
     aqui. Guardar o objeto e compará-lo por identidade funciona porque o
     estado do Svelte devolve sempre o mesmo objeto para a mesma linha, e
     guardá-lo aqui dentro não o troca por outro. É o que `removeServico` já
     faz com a peça, logo acima.
     novoServico: null = fechado. */
  let novoServico = $state(null)
  let salvandoServico = $state(false)
  let erroServico = $state(null)
  let campoNomeServico = $state(null)

  function abrirNovoServico(item, nome) {
    erroServico = null
    novoServico = { alvo: item, name: nome || '', price: '', category: '', time: '' }
    requestAnimationFrame(() => campoNomeServico?.focus())
  }

  async function salvarNovoServico() {
    erroServico = null
    const name = novoServico.name.trim()
    if (!name) {
      erroServico = 'Escreva o nome do serviço.'
      campoNomeServico?.focus()
      return
    }

    salvandoServico = true
    try {
      const criado = await api.createService({
        name,
        category: novoServico.category.trim(),
        priceCents: toCents(novoServico.price),
        time: novoServico.time.trim(),
      })
      await refresh()
      // Já escolhido na linha que pediu o cadastro, com nome e preço da
      // tabela — o mesmo que aconteceria se ele já estivesse lá.
      pickService(novoServico.alvo, criado.id)
      novoServico = null
    } catch (err) {
      erroServico = err.message
    } finally {
      salvandoServico = false
    }
  }

  function teclaNoServico(event) {
    if (event.key !== 'Enter') return
    event.preventDefault()
    salvarNovoServico()
  }

  // A conta mostrada aqui segue a mesma regra do banco: desconto e urgência
  // sobre o subtotal dos serviços.
  const conta = $derived(
    orderAmounts(
      form.pecas.flatMap((p) =>
        p.servicos.map((s) => ({ qty: s.qty, priceCents: toCents(s.price) })),
      ),
      form.discountPercent,
      form.rushPercent,
    ),
  )

  // Prazo entre a entrada e a entrega combinada, para avisar quando o pedido
  // é de urgência.
  const prazo = $derived(prazoEmHoras(form.date, form.due, form.dueTime))
  const urgente = $derived(prazo !== null && prazo < URGENCIA_HORAS)

  /* Conferência da notinha com o pedido ainda aberto no formulário. A
     impressora fica no balcão e a cliente leva o papel na hora, então a nota
     precisa poder sair antes de salvar — e é também como ver se ficou torta
     antes de gastar bobina. */
  let conferindo = $state(false)

  const clienteDoPedido = $derived(data.clients.find((c) => c.id === Number(form.clientId)))

  // O que a cliente já deixou: no pedido novo é o "Recebido agora" do balcão;
  // no que já existe são as baixas lançadas pela tela de pagamentos.
  const jaPago = $derived(editing ? Number(order.paidCents) || 0 : toCents(form.recebido))

  /* O pedido como ele ficaria se fosse salvo agora, no formato que o cupom
     espera. Os valores saem da conta do formulário, e não do pedido gravado:
     ela pode ter mexido nos serviços e ainda não ter salvado. */
  const pedidoDaNotinha = $derived({
    number: editing ? order.number : null,
    clientId: Number(form.clientId),
    clientName: clienteDoPedido?.name || '',
    date: form.date,
    due: form.due,
    dueTime: form.due ? form.dueTime : '',
    status: form.status,
    payment: form.payment,
    notes: form.notes,
    items: servicosDoFormulario().filter((i) => i.qty > 0),
    discountPercent: Number(form.discountPercent) || 0,
    rushPercent: Number(form.rushPercent) || 0,
    ...conta,
    paidCents: jaPago,
    balanceCents: conta.totalCents - jaPago,
  })

  // O que aparece na tela é o mesmo texto que sai no papel, caractere por
  // caractere.
  const textoDaNotinha = $derived(cupom(pedidoDaNotinha, clienteDoPedido))

  const tituloDoModal = $derived(
    conferindo
      ? 'Notinha do pedido'
      : editing
        ? `Editar pedido #${order.number}`
        : 'Novo pedido',
  )

  function conferirNotinha() {
    formError = problemaNoFormulario()
    if (formError) return
    conferindo = true
  }

  function imprimir() {
    window.print()
  }

  /* O que impede o pedido de seguir, seja para salvar, seja para imprimir:
     notinha com a cliente errada, ou sem serviço nenhum, não serve para nada.
     Devolve a mensagem para mostrar, ou null quando está tudo certo. */
  function problemaNoFormulario() {
    // Cadastro aberto e não salvo: avisa em vez de engolir o que ela digitou.
    if (novoCliente) return 'Salve ou cancele o cadastro da cliente antes de continuar.'
    if (novoServico) return 'Salve ou cancele o cadastro do serviço antes de continuar.'
    if (!Number(form.clientId)) return 'Escolha a cliente do pedido, ou cadastre uma nova.'
    if (servicosDoFormulario().filter((i) => i.qty > 0).length === 0) {
      return 'Adicione pelo menos um serviço.'
    }
    return null
  }

  function addPeca() {
    form.pecas.push({ ...pecaVazia(), servicos: [servicoVazio()] })
  }

  /* Fecha o cadastro de serviço se a linha que o pediu saiu do pedido.
     Sem isto o cadastro desapareceria da tela mas continuaria aberto por
     dentro, e a validação pediria para salvar ou cancelar um formulário que
     ela não tem mais como ver — o pedido ficaria travado. */
  function esquecerCadastroDe(servicos) {
    if (novoServico && servicos.includes(novoServico.alvo)) novoServico = null
  }

  function removePeca(index) {
    esquecerCadastroDe(form.pecas[index].servicos)
    form.pecas.splice(index, 1)
    // O pedido precisa de pelo menos um serviço para existir; o formulário
    // nunca fica sem nenhuma linha para preencher.
    if (form.pecas.length === 0) addPeca()
  }

  function addServico(peca) {
    peca.servicos.push(servicoVazio())
  }

  function removeServico(peca, index) {
    esquecerCadastroDe([peca.servicos[index]])
    peca.servicos.splice(index, 1)
    if (peca.servicos.length > 0) return

    // Peça sem serviço nenhum não tem o que fazer no pedido. Se era a única,
    // volta uma linha em branco em vez de deixar o formulário vazio.
    const i = form.pecas.indexOf(peca)
    if (form.pecas.length > 1) form.pecas.splice(i, 1)
    else peca.servicos.push(servicoVazio())
  }

  // Ao escolher um serviço da tabela, copia nome e preço para o item. O preço
  // fica editável depois, para permitir um ajuste pontual sem mexer na tabela.
  //
  // id null é o serviço personalizado. O nome e o preço que estavam ali ficam
  // como estão: viram o rascunho do campo de descrição, que é quase sempre
  // uma variação do serviço da tabela que ela acabou de olhar.
  function pickService(item, id) {
    item.serviceId = id
    const svc = data.services.find((s) => s.id === id)
    if (svc) {
      item.name = svc.name
      item.price = fromCents(svc.priceCents)
    }
  }

  async function save(event) {
    event.preventDefault()

    formError = problemaNoFormulario()
    if (formError) return

    const items = servicosDoFormulario().filter((i) => i.qty > 0)

    const payload = {
      clientId: Number(form.clientId),
      date: form.date,
      due: form.due,
      // Sem data marcada a hora não tem lugar na agenda; o backend também a
      // descarta, e limpar aqui evita salvar e ver o campo voltar vazio.
      dueTime: form.due ? form.dueTime : '',
      status: form.status,
      payment: form.payment,
      notes: form.notes,
      discountPercent: Number(form.discountPercent) || 0,
      rushPercent: Number(form.rushPercent) || 0,
      items,
    }

    saving = true
    try {
      const salvo = editing
        ? await api.updateOrder(order.id, payload)
        : await api.createOrder(payload)

      // O que a cliente deixou no balcão vira uma baixa do pedido recém
      // aberto. Só depois de ele existir: a baixa precisa de um pedido para
      // apontar.
      const recebido = toCents(form.recebido)
      if (!editing && recebido > 0) {
        try {
          await api.addPayment(salvo.id, {
            date: form.date || today(),
            valueCents: recebido,
            method: form.payment,
            notes: 'Recebido na abertura do pedido',
          })
        } catch (err) {
          // O pedido já foi gravado; só a baixa falhou. Fechar e avisar no
          // topo evita o pior desfecho: ela salvar de novo e o ateliê ficar
          // com o mesmo pedido duas vezes.
          await refresh()
          data.error =
            `O pedido #${salvo.number} foi salvo, mas o pagamento de ` +
            `${money(recebido)} não foi registrado: ${err.message} ` +
            `Lance a baixa pelo botão Pagamentos.`
          onclose()
          return
        }
      }

      await refresh()
      onclose()
    } catch (err) {
      // Mostra o erro dentro do formulário, não no aviso global do topo.
      formError = err.message
    } finally {
      saving = false
    }
  }
</script>

<Modal title={tituloDoModal} {onclose}>
  {#if conferindo}
    <!-- A notinha de um pedido que ainda não foi salvo: ela confere no papel,
         ou na tela, antes de gravar. O formulário continua aqui embaixo,
         apenas escondido, para ela voltar e achar tudo como deixou. -->
    <pre class="comprovante">{textoDaNotinha}</pre>

    <div class="modal-foot">
      <button type="button" class="btn light" onclick={() => (conferindo = false)}>
        Voltar ao pedido
      </button>
      <button type="button" class="btn" onclick={imprimir}>Imprimir</button>
    </div>
  {/if}

  <form onsubmit={save} hidden={conferindo}>
    <div class="grid2">
      <div class="form-group">
        <label for="oc">Cliente *</label>
        <div class="cliente-campo">
          <!-- A opção 0 é o lugar onde o <select> para quando ainda não há
               nenhuma cliente cadastrada; a validação do envio cobre ela. -->
          <select id="oc" bind:value={form.clientId}>
            <option value={0}>— escolha a cliente —</option>
            {#each data.clients as c (c.id)}
              <option value={c.id}>{c.name}</option>
            {/each}
          </select>
          {#if !novoCliente}
            <button type="button" class="btn light small" onclick={abrirNovoCliente}>
              + Cadastrar
            </button>
          {/if}
        </div>
      </div>
      <div class="form-group">
        <label for="od">Data de entrada</label>
        <input id="od" type="date" bind:value={form.date} />
      </div>
    </div>

    {#if novoCliente}
      <!-- Cadastro dentro do pedido. Não é um <form> dentro de outro — o HTML
           não permite —, por isso o Enter de cada campo é tratado à mão. -->
      <div class="cadastro-embutido">
        <div class="cadastro-embutido-titulo">
          <b>Cadastrar cliente</b>
          <button
            type="button"
            class="close"
            aria-label="Fechar o cadastro de cliente"
            onclick={() => (novoCliente = null)}
          >
            ×
          </button>
        </div>

        <div class="grid2">
          <div class="form-group">
            <label for="ncn">Nome *</label>
            <input
              id="ncn"
              bind:this={campoNomeCliente}
              bind:value={novoCliente.name}
              onkeydown={teclaNoCadastro}
            />
          </div>
          <div class="form-group">
            <label for="ncp">Telefone</label>
            <input
              id="ncp"
              bind:value={novoCliente.phone}
              onkeydown={teclaNoCadastro}
              placeholder="(35) 99999-9999"
            />
          </div>
        </div>

        <div class="form-group">
          <label for="nca">Endereço</label>
          <input id="nca" bind:value={novoCliente.address} onkeydown={teclaNoCadastro} />
        </div>

        <p class="field-dica">
          O telefone é o que permite avisar pelo WhatsApp quando a peça ficar
          pronta. Observações e o resto da ficha você completa depois, na tela
          de Clientes.
        </p>

        {#if erroCliente}
          <p class="field-error">{erroCliente}</p>
        {/if}

        <div class="cadastro-embutido-foot">
          <button
            type="button"
            class="btn light small"
            onclick={() => (novoCliente = null)}
          >
            Cancelar
          </button>
          <button
            type="button"
            class="btn small"
            disabled={salvandoCliente}
            onclick={salvarNovoCliente}
          >
            {salvandoCliente ? 'Salvando…' : 'Salvar cliente'}
          </button>
        </div>
      </div>
    {/if}

    <div class="grid2">
      <div class="form-group">
        <!-- O dia e a hora ficam no mesmo campo, lado a lado: a entrega é uma
             data e um horário, não duas informações separadas. -->
        <label for="odu">Entrega — dia e horário</label>
        <div class="entrega-campos">
          <input id="odu" type="date" bind:value={form.due} />
          <input
            id="oduh"
            type="time"
            bind:value={form.dueTime}
            aria-label="Horário de entrega"
          />
        </div>
        {#if form.dueTime && !form.due}
          <p class="field-dica">Marque também o dia, senão o horário não é guardado.</p>
        {/if}
      </div>
      <div class="form-group">
        <!-- As etapas ficam à vista, e não escondidas num <select>: era isso
             que fazia todo pedido nascer e morrer como orçamento. -->
        <span class="pseudo-label">Etapa do pedido</span>
        <div class="etapas" role="group" aria-label="Etapa do pedido">
          {#each ORDER_STATUSES as s (s)}
            <button
              type="button"
              class="etapa {statusClass(s)}"
              class:ativa={form.status === s}
              onclick={() => (form.status = s)}
            >
              {s}
            </button>
          {/each}
        </div>
      </div>
    </div>

    <div class="form-group">
      <label for="oitems">
        Peças e serviços
        <span style="font-weight:400;color:var(--muted)">
          uma peça por bloco, com os serviços dela dentro
        </span>
      </label>

      <div class="service-list" id="oitems">
        {#each form.pecas as peca, pi}
          <div class="peca-bloco">
            <div class="peca-cabecalho">
              <input
                list="pecas-do-atelie"
                placeholder="Peça — ex.: calça jeans"
                bind:value={peca.nome}
                aria-label="Peça de roupa"
              />
              <span class="peca-contagem">
                {peca.servicos.length}
                {peca.servicos.length === 1 ? 'serviço' : 'serviços'}
              </span>
              {#if form.pecas.length > 1}
                <button
                  type="button"
                  class="close"
                  aria-label="Remover esta peça e os serviços dela"
                  onclick={() => removePeca(pi)}
                >
                  ×
                </button>
              {/if}
            </div>

            <!-- Entrega e retirada desta peça. Ficam no cabeçalho do bloco, e
                 não em cada serviço, porque a cliente leva a peça inteira: a
                 bainha e o ajuste de cintura da mesma calça saem juntos. -->
            <div class="peca-entrega">
              <label>
                <span>Entrega desta peça</span>
                <input
                  type="date"
                  bind:value={peca.due}
                  aria-label="Data de entrega desta peça"
                />
              </label>
              <label>
                <span>Hora</span>
                <input
                  type="time"
                  bind:value={peca.dueTime}
                  disabled={!peca.due}
                  aria-label="Hora de entrega desta peça"
                />
              </label>
              <label class="peca-retirada">
                <input
                  type="checkbox"
                  checked={Boolean(peca.deliveredAt)}
                  onchange={(e) => marcarRetirada(peca, e.currentTarget.checked)}
                />
                <span>
                  {#if peca.deliveredAt}
                    A cliente levou em {fmtDate(peca.deliveredAt)}
                  {:else}
                    A cliente já levou
                  {/if}
                </span>
              </label>
            </div>

            {#if !peca.due}
              <p class="field-dica peca-dica">
                Sem data própria, esta peça segue a entrega do pedido
                {#if form.due}({fmtDateTime(form.due, form.dueTime)}){:else}(ainda
                  a combinar){/if}.
              </p>
            {/if}

            {#each peca.servicos as servico, si}
              <div class="service-item">
                <div class="service-row">
                  <EscolherServico
                    servicos={data.services}
                    serviceId={servico.serviceId}
                    onpick={(id) => pickService(servico, id)}
                    onnovo={(nome) => abrirNovoServico(servico, nome)}
                  />
                  <input
                    type="number"
                    min="1"
                    step="1"
                    bind:value={servico.qty}
                    aria-label="Quantidade"
                  />
                  <input
                    type="number"
                    min="0"
                    step="0.01"
                    bind:value={servico.price}
                    aria-label="Preço unitário"
                  />
                  <button
                    type="button"
                    class="close"
                    aria-label="Remover este serviço"
                    onclick={() => removeServico(peca, si)}
                  >
                    ×
                  </button>
                </div>
                {#if servico.serviceId === null}
                  <input
                    placeholder="Descreva o serviço"
                    bind:value={servico.name}
                    aria-label="Descrição do serviço personalizado"
                  />
                {/if}

                {#if novoServico?.alvo === servico}
                  <!-- Cadastro do serviço na linha que o pediu, e não no pé do
                       pedido: ela precisa ver em qual peça o serviço vai
                       entrar. Não é um <form> dentro de outro — o HTML não
                       permite —, por isso o Enter de cada campo é tratado à
                       mão. -->
                  <div class="cadastro-embutido">
                    <div class="cadastro-embutido-titulo">
                      <b>Cadastrar serviço na tabela de preços</b>
                      <button
                        type="button"
                        class="close"
                        aria-label="Fechar o cadastro de serviço"
                        onclick={() => (novoServico = null)}
                      >
                        ×
                      </button>
                    </div>

                    <div class="grid2">
                      <div class="form-group">
                        <label for="nsn">Nome *</label>
                        <input
                          id="nsn"
                          bind:this={campoNomeServico}
                          bind:value={novoServico.name}
                          onkeydown={teclaNoServico}
                        />
                      </div>
                      <div class="form-group">
                        <label for="nsp">Preço (R$)</label>
                        <input
                          id="nsp"
                          type="number"
                          min="0"
                          step="0.01"
                          bind:value={novoServico.price}
                          onkeydown={teclaNoServico}
                        />
                      </div>
                    </div>

                    <div class="grid2">
                      <div class="form-group">
                        <label for="nsc">Categoria</label>
                        <input
                          id="nsc"
                          list="categorias-do-atelie"
                          bind:value={novoServico.category}
                          onkeydown={teclaNoServico}
                          placeholder="Ex.: Conserto"
                        />
                      </div>
                      <div class="form-group">
                        <label for="nst">Tempo</label>
                        <input
                          id="nst"
                          bind:value={novoServico.time}
                          onkeydown={teclaNoServico}
                          placeholder="Ex.: 30 min"
                        />
                      </div>
                    </div>

                    <p class="field-dica">
                      Ao salvar, o serviço passa a valer para os próximos
                      pedidos e já entra neste, nesta peça. O preço continua
                      editável aqui no pedido, sem mexer na tabela.
                    </p>

                    {#if erroServico}
                      <p class="field-error">{erroServico}</p>
                    {/if}

                    <div class="cadastro-embutido-foot">
                      <button
                        type="button"
                        class="btn light small"
                        onclick={() => (novoServico = null)}
                      >
                        Cancelar
                      </button>
                      <button
                        type="button"
                        class="btn small"
                        disabled={salvandoServico}
                        onclick={salvarNovoServico}
                      >
                        {salvandoServico ? 'Salvando…' : 'Salvar serviço'}
                      </button>
                    </div>
                  </div>
                {/if}
              </div>
            {/each}

            <button type="button" class="btn light small" onclick={() => addServico(peca)}>
              + Adicionar serviço nesta peça
            </button>
          </div>
        {/each}
      </div>

      <!-- Uma lista só para todos os campos de peça: o datalist é referenciado
           pelo id e não precisa ser repetido a cada bloco. -->
      <datalist id="pecas-do-atelie">
        {#each sugestoesDePeca as p (p)}
          <option value={p}></option>
        {/each}
      </datalist>

      <!-- Idem para as categorias, usadas pelo cadastro de serviço. -->
      <datalist id="categorias-do-atelie">
        {#each categoriasDeServico as c (c)}
          <option value={c}></option>
        {/each}
      </datalist>
      <button type="button" class="btn light small" style="margin-top:8px" onclick={addPeca}>
        + Adicionar outra peça
      </button>
    </div>

    <div class="grid2">
      <div class="form-group">
        <label for="odesc">Desconto (%)</label>
        <input
          id="odesc"
          type="number"
          min="0"
          max="100"
          step="1"
          bind:value={form.discountPercent}
        />
      </div>
      <div class="form-group">
        <label for="ourg">Acréscimo de urgência (%)</label>
        <input
          id="ourg"
          type="number"
          min="0"
          max="100"
          step="1"
          bind:value={form.rushPercent}
        />
      </div>
    </div>

    {#if urgente}
      <div class="notice urgencia">
        Entrega em menos de {URGENCIA_HORAS} h
        {#if prazo >= 0}
          — faltam cerca de {Math.max(1, Math.round(prazo))} h.
        {:else}
          — o prazo combinado já passou.
        {/if}
        {#if Number(form.rushPercent) > 0}
          Acréscimo de urgência de {Number(form.rushPercent)}% aplicado.
        {:else}
          <button
            type="button"
            class="btn light small"
            style="margin-left:6px"
            onclick={() => (form.rushPercent = URGENCIA_PADRAO)}
          >
            Aplicar {URGENCIA_PADRAO}% de urgência
          </button>
        {/if}
      </div>
    {/if}

    <div class="grid2">
      <div class="form-group">
        <label for="opay">Forma de pagamento</label>
        <select id="opay" bind:value={form.payment}>
          {#each PAYMENT_METHODS as p (p)}
            <option value={p}>{p}</option>
          {/each}
        </select>
      </div>
      <div class="form-group">
        {#if editing}
          <span class="pseudo-label">Pagamento</span>
          <div class="pagamento-resumo">
            {#if faltaReceber(order) === 0}
              <span class="badge pago">pago</span>
            {:else}
              <span class="devendo">falta {money(faltaReceber(order))}</span>
              {#if order.paidCents > 0}
                <span class="agenda-resumo">de {money(order.totalCents)}</span>
              {/if}
            {/if}
          </div>
          <p class="field-dica">
            Para dar baixa, use o botão Pagamentos na lista de ordens: lá cada
            valor recebido fica com a sua data e a sua forma.
          </p>
        {:else}
          <label for="orec">Recebido agora (R$)</label>
          <input id="orec" type="number" min="0" step="0.01" bind:value={form.recebido} />
          <p class="field-dica">
            Deixe em branco se a cliente for pagar na entrega.
          </p>
        {/if}
      </div>
    </div>

    <div class="form-group">
      <label for="onotes">Observações</label>
      <textarea
        id="onotes"
        rows="3"
        bind:value={form.notes}
        placeholder="Ex.: ajustar 2 cm, cliente pediu prazo especial..."
      ></textarea>
    </div>

    <div class="summary conta">
      {#if conta.discountCents || conta.rushCents}
        <div class="conta-linha">
          <span>Serviços</span>
          <span>{money(conta.itemsCents)}</span>
        </div>
      {/if}
      {#if conta.discountCents}
        <div class="conta-linha desconto">
          <span>Desconto de {Number(form.discountPercent)}%</span>
          <span>− {money(conta.discountCents)}</span>
        </div>
      {/if}
      {#if conta.rushCents}
        <div class="conta-linha acrescimo">
          <span>Urgência de {Number(form.rushPercent)}%</span>
          <span>+ {money(conta.rushCents)}</span>
        </div>
      {/if}
      <div class="conta-linha total">
        <span>Total do pedido</span>
        <span>{money(conta.totalCents)}</span>
      </div>
    </div>

    {#if formError}
      <p class="field-error">{formError}</p>
    {/if}

    <div class="modal-foot">
      <button type="button" class="btn light" onclick={onclose}>Cancelar</button>
      <button type="button" class="btn light" onclick={conferirNotinha}>
        Conferir a notinha
      </button>
      <button class="btn" disabled={saving}>{saving ? 'Salvando…' : 'Salvar pedido'}</button>
    </div>
  </form>
</Modal>

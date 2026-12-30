# EventBridge — instruções para agentes
Leia docs/specification.md, docs/backlog.md e docs/adr antes de alterar código. As decisões confirmadas são obrigatórias; propostas técnicas podem ser revisadas com justificativa e aprovação humana.
- Go nativo, sem framework full-stack; código e identificadores em inglês, documentação e explicações em português.
- PostgreSQL, RabbitMQ e Docker desde o início. Angular só após o núcleo. MIT; nome provisório.
- Trabalhe somente na história solicitada. Primeiro explique conceitos Go, apresente plano, arquivos, riscos, alternativas e testes; aguarde aprovação do plano antes de editar.
- Não copiar arquitetura PHP mecanicamente. Prefira stdlib, interfaces pequenas, composição explícita e dependências justificadas.
- Segurança: não registrar segredos; não desabilitar SSRF, autenticação, isolamento ou validações para facilitar testes; testes locais com exceções restritas.
- Preservar transações, idempotência, leases e ACK após commit. Não alegar exactly-once.
- Execute gofmt, go vet e testes aplicáveis; relate comandos e resultados reais, inclusive bloqueios. Não invente testes bem-sucedidos.
- Atualize documentação e ADR quando necessário. Não faça commit, push, deploy ou próxima história sem solicitação. Não substituir alterações existentes do usuário.
- Ao concluir: resumo, arquivos, critérios de aceite, testes, explicação pedagógica e limitações.

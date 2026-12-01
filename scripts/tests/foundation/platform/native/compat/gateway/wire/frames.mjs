export const protocols = ['claude', 'openai-chat', 'openai-response', 'gemini'];
export function request(protocol, stream) {
  const common = { model: 'alias', stream };
  if (protocol === 'claude') return ['/v1/messages', { ...common, max_tokens: 64, messages: [{ role: 'user', content: 'hello' }] }];
  if (protocol === 'openai-chat') return ['/v1/chat/completions', { ...common, max_tokens: 64, messages: [{ role: 'user', content: 'hello' }] }];
  if (protocol === 'openai-response') return ['/v1/responses', { ...common, max_output_tokens: 64, input: 'hello' }];
  return [`/v1beta/models/alias:${stream ? 'streamGenerateContent' : 'generateContent'}`, { contents: [{ role: 'user', parts: [{ text: 'hello' }] }] }];
}
export function vendor(protocol, stream, holdEOF = null) {
  const json = {
    claude: { id: 'msg-fixed', type: 'message', role: 'assistant', model: 'vendor-model', content: [{ type: 'text', text: 'hello 🌍' }], stop_reason: 'end_turn', usage: { input_tokens: 7, output_tokens: 3 } },
    'openai-chat': { id: 'chat-fixed', object: 'chat.completion', model: 'vendor-model', choices: [{ index: 0, message: { role: 'assistant', content: 'hello 🌍' }, finish_reason: 'stop' }], usage: { prompt_tokens: 7, completion_tokens: 3, total_tokens: 10 } },
    'openai-response': { id: 'resp-fixed', object: 'response', status: 'completed', model: 'vendor-model', output: [{ id: 'item-fixed', type: 'message', role: 'assistant', status: 'completed', content: [{ type: 'output_text', text: 'hello 🌍', annotations: [] }] }], usage: { input_tokens: 7, output_tokens: 3, total_tokens: 10 } },
    gemini: { candidates: [{ index: 0, content: { role: 'model', parts: [{ text: 'hello 🌍' }] }, finishReason: 'STOP' }], usageMetadata: { promptTokenCount: 7, candidatesTokenCount: 3, totalTokenCount: 10 } }
  };
  if (!stream) return Response.json(json[protocol]);
  const event = (name, value) => `${name ? 'event: ' + name + '\n' : ''}data: ${typeof value === 'string' ? value : JSON.stringify(value)}\n\n`;
  const text = {
    claude: event('message_start', { type: 'message_start', message: { ...json.claude, content: [], stop_reason: null, usage: { input_tokens: 7, output_tokens: 0 } } }) + event('content_block_start', { type: 'content_block_start', index: 0, content_block: { type: 'text', text: '' } }) + event('content_block_delta', { type: 'content_block_delta', index: 0, delta: { type: 'text_delta', text: 'hello 🌍' } }) + event('content_block_stop', { type: 'content_block_stop', index: 0 }) + event('message_delta', { type: 'message_delta', delta: { stop_reason: 'end_turn', stop_sequence: null }, usage: { output_tokens: 3 } }) + event('message_stop', { type: 'message_stop' }),
    'openai-chat': event('', { id: 'chat-fixed', choices: [{ index: 0, delta: { role: 'assistant', content: 'hello 🌍' }, finish_reason: null }] }) + event('', { id: 'chat-fixed', choices: [{ index: 0, delta: {}, finish_reason: 'stop' }], usage: json['openai-chat'].usage }) + event('', '[DONE]'),
    'openai-response': event('response.created', { type: 'response.created', response: { ...json['openai-response'], status: 'in_progress', output: [] } }) + event('response.output_item.added', { type: 'response.output_item.added', output_index: 0, item: { id: 'item-fixed', type: 'message', role: 'assistant', status: 'in_progress', content: [] } }) + event('response.content_part.added', { type: 'response.content_part.added', output_index: 0, content_index: 0, part: { type: 'output_text', text: '', annotations: [] } }) + event('response.output_text.delta', { type: 'response.output_text.delta', output_index: 0, content_index: 0, delta: 'hello 🌍' }) + event('response.output_text.done', { type: 'response.output_text.done', output_index: 0, content_index: 0, text: 'hello 🌍' }) + event('response.content_part.done', { type: 'response.content_part.done', output_index: 0, content_index: 0, part: json['openai-response'].output[0].content[0] }) + event('response.output_item.done', { type: 'response.output_item.done', output_index: 0, item: json['openai-response'].output[0] }) + event('response.completed', { type: 'response.completed', response: json['openai-response'] }),
    gemini: event('', json.gemini)
  }[protocol];
  const bytes = new TextEncoder().encode(text);
  return new Response(new ReadableStream({ start(controller) { for (const value of bytes) controller.enqueue(Uint8Array.of(value)); if (holdEOF) holdEOF.then(() => controller.close()); else controller.close(); } }), { headers: { 'content-type': 'text/event-stream' } });
}
export function assertJSON(assert, protocol, body) {
  if (protocol === 'claude') { assert.equal(body.content[0].text, 'hello 🌍'); assert.equal(body.stop_reason, 'end_turn'); assert.equal(body.usage.input_tokens, 7); assert.equal(body.usage.output_tokens, 3); }
  if (protocol === 'openai-chat') { assert.equal(body.choices[0].message.content, 'hello 🌍'); assert.equal(body.choices[0].finish_reason, 'stop'); assert.equal(body.usage.prompt_tokens, 7); assert.equal(body.usage.completion_tokens, 3); }
  if (protocol === 'openai-response') { assert.equal(body.output[0].content[0].text, 'hello 🌍'); assert.equal(body.status, 'completed'); assert.equal(body.usage.input_tokens, 7); assert.equal(body.usage.output_tokens, 3); }
  if (protocol === 'gemini') { assert.equal(body.candidates[0].content.parts[0].text, 'hello 🌍'); assert.equal(body.candidates[0].finishReason, 'STOP'); assert.equal(body.usageMetadata.promptTokenCount, 7); assert.equal(body.usageMetadata.candidatesTokenCount, 3); }
}

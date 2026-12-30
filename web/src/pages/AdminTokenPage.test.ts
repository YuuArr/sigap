import { describe, expect, test } from 'vitest'
import { agentCommand } from './AdminTokenPage'

describe('agentCommand', () => {
  test('includes the server, token and division', () => {
    expect(agentCommand('https://meja.example', 'abc', 'SDM')).toBe(
      'meja-bantu-agent.exe enroll --server https://meja.example --token abc --division SDM',
    )
  })

  test('leaves the division out when empty', () => {
    expect(agentCommand('https://meja.example', 'abc', '')).not.toContain('--division')
  })
})

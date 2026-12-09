import { test, expect, visit, captureReview, expectNoOverflow } from '../fixtures'

test('display density applies immediately and persists across visits @actor', async ({landlord}) => {
  await visit(landlord,'/workspace/settings?section=lists')
  const initial = await landlord.locator('input[name="density"]:checked').inputValue()
  const choice = landlord.locator('input[name="density"][value="compact"]')
  const textSize = landlord.locator('select[name="text_size"]')
  const initialSize = await textSize.inputValue()
  try {
    await choice.check()
    await expect(landlord.locator('body')).toHaveAttribute('data-ui-density','compact')
    await textSize.selectOption('110')
    await landlord.getByRole('button',{name:'Save settings',exact:true}).click()
    await expect(landlord.locator('body')).toHaveAttribute('data-ui-density','compact')
    await visit(landlord,'/apps')
    await expect(landlord.locator('body')).toHaveAttribute('data-ui-density','compact')
    await visit(landlord,'/workspace/settings?section=lists')
    await expect(choice).toBeChecked()
    await expect(textSize).toHaveValue('110')
    await expectNoOverflow(landlord)
    await captureReview(landlord,'display-compact')
  } finally {
    await visit(landlord,'/workspace/settings?section=lists')
    await landlord.locator('input[name="density"][value="'+initial+'"]').check()
    await textSize.selectOption(initialSize)
    await landlord.getByRole('button',{name:'Save settings',exact:true}).click()
  }
})

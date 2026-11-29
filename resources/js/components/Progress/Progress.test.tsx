import {render,screen} from '@testing-library/react'
import {expect,it} from 'vitest'
import {Progress} from './Progress'
it('labels and clamps native progress',()=>{
  const {rerender}=render(<><h2 id="job">Job</h2><Progress labelledby="job" value={130}/></>)
  expect(screen.getByRole('progressbar',{name:'Job'})).toHaveAttribute('value','100')
  rerender(<><h2 id="job">Job</h2><Progress labelledby="job" value={-5}/></>)
  expect(screen.getByRole('progressbar',{name:'Job'})).toHaveAttribute('value','0')
})

# payroll staging

The intended owner is the Gorazana `payroll` package. These files preserve the original core sources for the move.

## Step 5 registry and contract retirement

The following files are preserved byte for byte from Core source `d3d2ba86c61c22bc68693c14421bac8d8f5b7cd7`. They are design source, not compiled packages or forwarding APIs.

| Original core path | Staged source |
| --- | --- |
| `contracts/hr/doc.go` | [contracts/hr/doc.go.txt](contracts/hr/doc.go.txt) |
| `contracts/hr/hrtest/doc.go` | [contracts/hr/hrtest/doc.go.txt](contracts/hr/hrtest/doc.go.txt) |
| `contracts/hr/hrtest/hrtest.go` | [contracts/hr/hrtest/hrtest.go.txt](contracts/hr/hrtest/hrtest.go.txt) |
| `contracts/hr/hrtest/hrtest_test.go` | [contracts/hr/hrtest/hrtest_test.go.txt](contracts/hr/hrtest/hrtest_test.go.txt) |
| `contracts/hr/payroll_rules.go` | [contracts/hr/payroll_rules.go.txt](contracts/hr/payroll_rules.go.txt) |
| `contracts/hr/payroll_vouchers.go` | [contracts/hr/payroll_vouchers.go.txt](contracts/hr/payroll_vouchers.go.txt) |

The combined payroll/conversion registry implementation and tests are preserved under [pipelines](../pipelines/README.md). The workforce contract is preserved under [people](../people/README.md).

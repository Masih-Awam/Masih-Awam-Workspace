package codegen

func emitServerAction(ir IRProject, filePath string, act IRFlow) string {
	return compileFlowAction(ir, filePath, act, false)
}

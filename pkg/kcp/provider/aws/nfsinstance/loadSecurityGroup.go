package nfsinstance

import (
	"context"

	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/composed"
	awsmeta "github.com/kyma-project/cloud-manager/pkg/kcp/provider/aws/meta"
	"github.com/kyma-project/cloud-manager/pkg/util"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func loadSecurityGroup(ctx context.Context, st composed.State) (error, context.Context) {
	logger := composed.LoggerFromCtx(ctx)
	state := st.(*State)
	if state.securityGroup != nil {
		return nil, ctx
	}

	if len(state.securityGroupId) == 0 {
		logger.Info("Missing security group id!!!")
		return composed.NewStatusPatcherComposed(state.ObjAsNfsInstance()).
			MutateStatus(func(obj *cloudcontrolv1beta1.NfsInstance) {
				obj.Status.State = cloudcontrolv1beta1.StateError
				meta.SetStatusCondition(&obj.Status.Conditions, metav1.Condition{
					Type:               cloudcontrolv1beta1.ConditionTypeReady,
					Status:             metav1.ConditionFalse,
					ObservedGeneration: obj.Generation,
					Reason:             cloudcontrolv1beta1.ReasonCloudProviderError,
					Message:            "Unable to load security group",
				})
			}).
			OnSuccess(composed.RequeueAfter(util.Timing.T300000ms())).
			OnStatusChanged(composed.Log("Missing security group id!!!")).
			Run(ctx, state.Cluster().K8sClient())
	}

	sg, err := state.awsClient.DescribeSecurityGroups(
		ctx,
		[]ec2types.Filter{
			{
				Name:   new("vpc-id"),
				Values: []string{state.IpRange().Status.VpcId},
			},
		},
		[]string{state.securityGroupId},
	)
	if err != nil {
		return awsmeta.LogErrorAndReturn(err, "Error loading security group", ctx)
	}
	if len(sg) < 1 {
		return composed.NewStatusPatcherComposed(state.ObjAsNfsInstance()).
			MutateStatus(func(obj *cloudcontrolv1beta1.NfsInstance) {
				meta.SetStatusCondition(obj.Conditions(), metav1.Condition{
					Type:    cloudcontrolv1beta1.ConditionTypeReady,
					Status:  metav1.ConditionFalse,
					Reason:  cloudcontrolv1beta1.ReasonCloudProviderError,
					Message: "Unable to load security group",
				})
				obj.Status.State = cloudcontrolv1beta1.StateError
			}).
			OnSuccess(composed.RequeueAfter(util.Timing.T300000ms())).
			OnStatusChanged(composed.Log("Missing security group id!!!")).
			Run(ctx, state.Cluster().K8sClient())
	}

	state.securityGroup = &sg[0]

	return nil, ctx
}
